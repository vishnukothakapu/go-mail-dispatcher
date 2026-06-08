package main

import (
	"database/sql"
	"log"
	"sync"
	"text/template"
)

func loadCampaignJobs(db *sql.DB, targetSegment string, t *template.Template, ch chan<- DispatchJob, taskWg *sync.WaitGroup) error {
	var rows *sql.Rows
	var err error

	if targetSegment != "" {
		rows, err = db.Query(`SELECT name, email FROM recipients WHERE segment = ?`, targetSegment)
	} else {
		rows, err = db.Query(`SELECT name, email FROM recipients`)
	}

	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name, email string
		if err := rows.Scan(&name, &email); err != nil {
			log.Printf("Failed to scan row: %v", err)
			continue
		}

		taskWg.Add(1)
		ch <- DispatchJob{
			Recipient: Recipient{
				Name:  name,
				Email: email,
			},
			Template: t,
		}
	}
	return rows.Err()
}
