package main

import (
	"bytes"
	"log"
	"net/http"
	"sync"
	"text/template"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Recipient struct {
	Name    string
	Email   string
	Retries int
}

type Campaign struct {
	ID            int
	Name          string
	TargetSegment string
	TemplateFile  string
	TemplateContent string
}

type DispatchJob struct {
	Recipient Recipient
	Template  *template.Template
}

var (
	emailsSentTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "emails_sent_total",
		Help: "The total number of successfully sent emails",
	})
	emailsFailedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "emails_failed_total",
		Help: "The total number of permanently failed emails",
	})
	emailsRetriedTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "emails_retried_total",
		Help: "The total number of retried emails",
	})
	emailProcessingDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "email_processing_duration_seconds",
		Help:    "Histogram of email processing durations",
		Buckets: prometheus.DefBuckets,
	})
)

func main() {
	go func() {
		http.Handle("/metrics", promhttp.Handler())
		log.Println("Starting metrics server on :2112")
		if err := http.ListenAndServe(":2112", nil); err != nil {
			log.Fatalf("Metrics server failed: %v", err)
		}
	}()

	db := InitDB()
	defer db.Close()
	SeedDBFromCSV(db, "./emails.csv")

	jobChannel := make(chan DispatchJob, 100)
	retryCh := make(chan DispatchJob, 100)

	var taskWg sync.WaitGroup

	campaigns := GetActiveCampaigns(db)
	for _, c := range campaigns {
		var t *template.Template
		var err error

		if c.TemplateContent != "" {
			t, err = template.New(c.Name).Parse(c.TemplateContent)
		} else {
			t, err = template.ParseFiles(c.TemplateFile)
		}
		if err != nil {
			log.Printf("Failed to parse template for campaign %s: %v", c.Name, err)
			continue
		}
		go func(camp Campaign, tpl *template.Template) {
			loadCampaignJobs(db, camp.TargetSegment, tpl, jobChannel, &taskWg)
		}(c, t)
	}

	go func() {
		taskWg.Wait()
		close(jobChannel)
		close(retryCh)
	}()

	var wg sync.WaitGroup

	limiter := time.NewTicker(100 * time.Millisecond)
	defer limiter.Stop()

	workerCount := 5
	for i := 1; i <= workerCount; i++ {
		wg.Add(1)
		go emailWorker(i, jobChannel, retryCh, &wg, &taskWg, limiter.C)
	}
	wg.Wait()
}

func executeTemplate(t *template.Template, r Recipient) (string, error) {
	var tpl bytes.Buffer
	err := t.Execute(&tpl, r)
	if err != nil {
		return "", err
	}
	return tpl.String(), nil
}
