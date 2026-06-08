package main

import (
	"database/sql"
	"encoding/csv"
	"log"
	"os"

	_ "modernc.org/sqlite"
)

func InitDB() *sql.DB {
	db, err := sql.Open("sqlite", "contacts.db")
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}

	createTableQuery := `
	CREATE TABLE IF NOT EXISTS recipients (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		email TEXT NOT NULL UNIQUE,
		segment TEXT NOT NULL DEFAULT 'general'
	);`

	_, err = db.Exec(createTableQuery)
	if err != nil {
		log.Fatalf("Failed to create table: %v", err)
	}

	// Safely attempt to add the segment column if the table already existed without it
	_, _ = db.Exec(`ALTER TABLE recipients ADD COLUMN segment TEXT NOT NULL DEFAULT 'general';`)

	createCampaignsTableQuery := `
	CREATE TABLE IF NOT EXISTS campaigns (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		target_segment TEXT NOT NULL,
		template_file TEXT NOT NULL,
		template_content TEXT NOT NULL DEFAULT ''
	);`

	_, err = db.Exec(createCampaignsTableQuery)
	if err != nil {
		log.Fatalf("Failed to create campaigns table: %v", err)
	}

	_, _ = db.Exec(`ALTER TABLE campaigns ADD COLUMN template_content TEXT NOT NULL DEFAULT '';`)

	var count int
	db.QueryRow(`SELECT COUNT(*) FROM campaigns`).Scan(&count)
	if count == 0 {
		defaultContent := "To: {{.Email}}\r\nSubject: Welcome to DevflowPro, {{.Name}}!\r\n\r\nHi {{.Name}},\r\n\r\nWe're thrilled to have you on board! At DevflowPro, we're dedicated to making your workflow as smooth and efficient as possible.\r\n\r\nIf you have any questions or need assistance getting started, feel free to reply to this email.\r\n\r\nBest regards,\r\nThe DevflowPro Team"
		db.Exec(`INSERT INTO campaigns (name, target_segment, template_file, template_content) VALUES ('Welcome Campaign', '', '', ?)`, defaultContent)
	}

	return db
}

func GetActiveCampaigns(db *sql.DB) []Campaign {
	var campaigns []Campaign
	rows, err := db.Query(`SELECT id, name, target_segment, template_file, template_content FROM campaigns`)
	if err != nil {
		log.Fatalf("Failed to query campaigns: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c Campaign
		if err := rows.Scan(&c.ID, &c.Name, &c.TargetSegment, &c.TemplateFile, &c.TemplateContent); err != nil {
			log.Printf("Failed to scan campaign: %v", err)
			continue
		}
		campaigns = append(campaigns, c)
	}
	return campaigns
}

func SeedDBFromCSV(db *sql.DB, filePath string) {
	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		log.Fatalf("Failed to open CSV for seeding: %v", err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	records, err := r.ReadAll()
	if err != nil {
		log.Fatalf("Failed to read CSV: %v", err)
	}

	if len(records) > 0 {
		for _, record := range records[1:] {
			name := record[0]
			email := record[1]

			_, err := db.Exec(`INSERT OR IGNORE INTO recipients (name, email, segment) VALUES (?, ?, 'general')`, name, email)
			if err != nil {
				log.Printf("Failed to insert %s: %v", email, err)
			}
		}
		log.Println("Database seeded from CSV.")
	}
}
