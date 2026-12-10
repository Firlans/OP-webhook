package openproject

import (
	"encoding/json"
	"strings"
)

// WebhookEvent represents an incoming OpenProject webhook JSON payload.
type WebhookEvent struct {
	Action      string          `json:"action"`
	Event       string          `json:"event"`
	Timestamp   string          `json:"timestamp"`
	WorkPackage *WorkPackage    `json:"work_package"`
	Project     *Project        `json:"project"`
	TimeEntry   *TimeEntry      `json:"time_entry"`
	Attachment  *Attachment     `json:"attachment"`
	Activity    *Activity       `json:"activity"`
	Actor       *User           `json:"actor"`
	Payload     json.RawMessage `json:"payload"`
}

// EventName returns the normalized event identifier from Action or Event.
func (e WebhookEvent) EventName() string {
	if strings.TrimSpace(e.Action) != "" {
		return strings.TrimSpace(e.Action)
	}
	return strings.TrimSpace(e.Event)
}

// Normalize inspects a generic Payload field (when present) and populates the typed entity field.
func (e *WebhookEvent) Normalize() {
	if len(e.Payload) == 0 || string(e.Payload) == "null" {
		return
	}

	var meta struct {
		Type string `json:"_type"`
	}
	if err := json.Unmarshal(e.Payload, &meta); err != nil {
		return
	}

	switch meta.Type {
	case "WorkPackage":
		if e.WorkPackage == nil {
			var wp WorkPackage
			if json.Unmarshal(e.Payload, &wp) == nil {
				e.WorkPackage = &wp
			}
		}
	case "Project":
		if e.Project == nil {
			var p Project
			if json.Unmarshal(e.Payload, &p) == nil {
				e.Project = &p
			}
		}
	case "TimeEntry":
		if e.TimeEntry == nil {
			var te TimeEntry
			if json.Unmarshal(e.Payload, &te) == nil {
				e.TimeEntry = &te
			}
		}
	case "Attachment":
		if e.Attachment == nil {
			var a Attachment
			if json.Unmarshal(e.Payload, &a) == nil {
				e.Attachment = &a
			}
		}
	default:
		if strings.HasPrefix(meta.Type, "Activity") && e.Activity == nil {
			var act Activity
			if json.Unmarshal(e.Payload, &act) == nil {
				e.Activity = &act
			}
		}
	}
}

// FormattableText represents OpenProject's {format, raw, html} text object.
type FormattableText struct {
	Format string `json:"format"`
	Raw    string `json:"raw"`
	HTML   string `json:"html"`
}

// Link represents a HAL+JSON _links entry.
type Link struct {
	Href  string `json:"href"`
	Title string `json:"title"`
}

// User represents an OpenProject user entity (used for actor and _embedded user references).
type User struct {
	Type  string `json:"_type"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Login string `json:"login"`
	Email string `json:"email"`
	Links struct {
		Self Link `json:"self"`
	} `json:"_links"`
}

// WorkPackage represents an OpenProject work package entity.
type WorkPackage struct {
	Type           string          `json:"_type"`
	ID             int64           `json:"id"`
	Subject        string          `json:"subject"`
	Description    FormattableText `json:"description"`
	StartDate      string          `json:"startDate"`
	DueDate        string          `json:"dueDate"`
	Date           string          `json:"date"`
	EstimatedTime  string          `json:"estimatedTime"`
	PercentageDone *int            `json:"percentageDone"`
	CreatedAt      string          `json:"createdAt"`
	UpdatedAt      string          `json:"updatedAt"`
	Links          struct {
		Self        Link            `json:"self"`
		Project     Link            `json:"project"`
		Status      Link            `json:"status"`
		Type        Link            `json:"type"`
		Priority    Link            `json:"priority"`
		Author      Link            `json:"author"`
		Assignee    Link            `json:"assignee"`
		Responsible Link            `json:"responsible"`
		Version     Link            `json:"version"`
		Category    Link            `json:"category"`
		Watchers    json.RawMessage `json:"watchers"`
	} `json:"_links"`
	Embedded struct {
		Author      *User           `json:"author"`
		Assignee    *User           `json:"assignee"`
		Responsible *User           `json:"responsible"`
		Watchers    json.RawMessage `json:"watchers"`
	} `json:"_embedded"`
}

// Project represents an OpenProject project entity.
type Project struct {
	Type        string          `json:"_type"`
	ID          int64           `json:"id"`
	Identifier  string          `json:"identifier"`
	Name        string          `json:"name"`
	Active      *bool           `json:"active"`
	Public      *bool           `json:"public"`
	Description FormattableText `json:"description"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	Links       struct {
		Self   Link `json:"self"`
		Status Link `json:"status"`
		Parent Link `json:"parent"`
	} `json:"_links"`
}

// TimeEntry represents an OpenProject time entry entity.
type TimeEntry struct {
	Type      string          `json:"_type"`
	ID        int64           `json:"id"`
	Comment   FormattableText `json:"comment"`
	SpentOn   string          `json:"spentOn"`
	Hours     string          `json:"hours"`
	Ongoing   bool            `json:"ongoing"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
	Links     struct {
		Self        Link `json:"self"`
		Project     Link `json:"project"`
		WorkPackage Link `json:"workPackage"`
		User        Link `json:"user"`
		Activity    Link `json:"activity"`
	} `json:"_links"`
	Embedded struct {
		User        *User        `json:"user"`
		WorkPackage *WorkPackage `json:"workPackage"`
	} `json:"_embedded"`
}

// Attachment represents an OpenProject attachment entity.
type Attachment struct {
	Type        string          `json:"_type"`
	ID          int64           `json:"id"`
	FileName    string          `json:"fileName"`
	FileSize    int64           `json:"fileSize"`
	ContentType string          `json:"contentType"`
	Description FormattableText `json:"description"`
	CreatedAt   string          `json:"createdAt"`
	Links       struct {
		Self      Link `json:"self"`
		Author    Link `json:"author"`
		Container Link `json:"container"`
	} `json:"_links"`
	Embedded struct {
		Author    *User           `json:"author"`
		Container json.RawMessage `json:"container"`
	} `json:"_embedded"`
}

// Activity represents an OpenProject work package comment / journal activity entity.
type Activity struct {
	Type      string          `json:"_type"`
	ID        int64           `json:"id"`
	Internal  bool            `json:"internal"`
	Comment   FormattableText `json:"comment"`
	CreatedAt string          `json:"createdAt"`
	Links     struct {
		Self        Link `json:"self"`
		User        Link `json:"user"`
		WorkPackage Link `json:"workPackage"`
	} `json:"_links"`
	Embedded struct {
		User        *User        `json:"user"`
		WorkPackage *WorkPackage `json:"workPackage"`
	} `json:"_embedded"`
}
