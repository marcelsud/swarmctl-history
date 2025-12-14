package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const schema = `
CREATE TABLE IF NOT EXISTS deploys (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    stack_name TEXT NOT NULL,
    deployed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    compose_content TEXT NOT NULL,
    images TEXT NOT NULL,
    commit_hash TEXT,
    notes TEXT
);

CREATE INDEX IF NOT EXISTS idx_stack_deployed ON deploys(stack_name, deployed_at DESC);
`

// DeployRecord represents a deploy in the history
type DeployRecord struct {
	ID             int               `json:"id"`
	StackName      string            `json:"stack_name"`
	DeployedAt     time.Time         `json:"deployed_at"`
	ComposeContent string            `json:"compose_content"`
	Images         map[string]string `json:"images"`
	CommitHash     string            `json:"commit_hash,omitempty"`
	Notes          string            `json:"notes,omitempty"`
}

// DB wraps the SQLite database
type DB struct {
	db *sql.DB
}

// Open opens the database and creates tables if needed
func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Create tables
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create schema: %w", err)
	}

	return &DB{db: db}, nil
}

// Close closes the database
func (d *DB) Close() error {
	return d.db.Close()
}

// Record records a new deploy
func (d *DB) Record(stackName, composeContent string, images map[string]string, commitHash, notes string) error {
	imagesJSON, err := json.Marshal(images)
	if err != nil {
		return fmt.Errorf("failed to marshal images: %w", err)
	}

	_, err = d.db.Exec(
		`INSERT INTO deploys (stack_name, compose_content, images, commit_hash, notes) VALUES (?, ?, ?, ?, ?)`,
		stackName, composeContent, string(imagesJSON), commitHash, notes,
	)
	if err != nil {
		return fmt.Errorf("failed to insert deploy: %w", err)
	}

	// Clean up old deploys (keep last 10)
	_, err = d.db.Exec(`
		DELETE FROM deploys
		WHERE stack_name = ? AND id NOT IN (
			SELECT id FROM deploys WHERE stack_name = ? ORDER BY deployed_at DESC LIMIT 10
		)
	`, stackName, stackName)
	if err != nil {
		// Log but don't fail
		fmt.Printf("Warning: failed to cleanup old deploys: %v\n", err)
	}

	return nil
}

// List returns the deploy history for a stack
func (d *DB) List(stackName string, limit int) ([]DeployRecord, error) {
	rows, err := d.db.Query(`
		SELECT id, stack_name, deployed_at, compose_content, images, COALESCE(commit_hash, ''), COALESCE(notes, '')
		FROM deploys
		WHERE stack_name = ?
		ORDER BY deployed_at DESC
		LIMIT ?
	`, stackName, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query deploys: %w", err)
	}
	defer rows.Close()

	var records []DeployRecord
	for rows.Next() {
		var r DeployRecord
		var imagesJSON string
		var deployedAt string

		if err := rows.Scan(&r.ID, &r.StackName, &deployedAt, &r.ComposeContent, &imagesJSON, &r.CommitHash, &r.Notes); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Parse time - try multiple formats
		r.DeployedAt = parseTime(deployedAt)

		// Parse images
		if err := json.Unmarshal([]byte(imagesJSON), &r.Images); err != nil {
			r.Images = make(map[string]string)
		}

		records = append(records, r)
	}

	return records, nil
}

// Get returns a specific deploy by offset (0 = most recent, 1 = previous, etc.)
func (d *DB) Get(stackName string, offset int) (*DeployRecord, error) {
	// Convert negative offset to positive (for backwards compatibility)
	if offset < 0 {
		offset = -offset
	}

	row := d.db.QueryRow(`
		SELECT id, stack_name, deployed_at, compose_content, images, COALESCE(commit_hash, ''), COALESCE(notes, '')
		FROM deploys
		WHERE stack_name = ?
		ORDER BY deployed_at DESC
		LIMIT 1 OFFSET ?
	`, stackName, offset)

	var r DeployRecord
	var imagesJSON string
	var deployedAt string

	if err := row.Scan(&r.ID, &r.StackName, &deployedAt, &r.ComposeContent, &imagesJSON, &r.CommitHash, &r.Notes); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("no deploy found at offset %d", offset)
		}
		return nil, fmt.Errorf("failed to scan row: %w", err)
	}

	// Parse time - try multiple formats
	r.DeployedAt = parseTime(deployedAt)

	// Parse images
	if err := json.Unmarshal([]byte(imagesJSON), &r.Images); err != nil {
		r.Images = make(map[string]string)
	}

	return &r, nil
}

// parseTime tries multiple time formats to parse SQLite timestamps
func parseTime(s string) time.Time {
	formats := []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05",
		time.RFC3339,
		time.DateTime,
	}
	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
