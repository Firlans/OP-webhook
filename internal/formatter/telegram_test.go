package formatter

import (
	"encoding/json"
	"strings"
	"testing"

	"op-webhook/internal/openproject"
)

func TestFormatWorkPackageAndEscaping(t *testing.T) {
	raw := `{
		"action": "work_package:created",
		"work_package": {
			"_type": "WorkPackage",
			"id": 123,
			"subject": "Fix <script> & login bug",
			"dueDate": "2026-12-20",
			"percentageDone": 40,
			"description": { "raw": "Detail <b>penting</b>" },
			"_links": {
				"project": { "title": "Core & API" },
				"status": { "title": "In Progress" },
				"type": { "title": "Bug" },
				"priority": { "title": "High" },
				"author": { "title": "Alice" },
				"assignee": { "title": "Bob" }
			}
		}
	}`

	var ev openproject.WebhookEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	msg := FormatTelegramHTML(ev, "https://op.example.com")

	expectedSubstrings := []string{
		"Work Package Dibuat",
		`href="https://op.example.com/work_packages/123"`,
		"[Bug] #123 Fix &lt;script&gt; &amp; login bug",
		"<b>Proyek:</b> Core &amp; API",
		"<b>Status:</b> In Progress",
		"<b>Prioritas:</b> High",
		"<b>Penanggung Jawab:</b> Bob",
		"<b>Tenggat:</b> 2026-12-20",
		"<b>Progres:</b> 40%",
		"&lt;b&gt;penting&lt;/b&gt;",
	}
	for _, want := range expectedSubstrings {
		if !strings.Contains(msg, want) {
			t.Errorf("formatted message missing %q\ngot:\n%s", want, msg)
		}
	}
}

func TestFormatWrappedPayloadProject(t *testing.T) {
	raw := `{
		"action": "project.updated",
		"payload": {
			"_type": "Project",
			"id": 7,
			"identifier": "mobile-app",
			"name": "Mobile App",
			"active": true,
			"_links": {
				"status": { "title": "On track" }
			}
		}
	}`

	var ev openproject.WebhookEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	msg := FormatTelegramHTML(ev, "https://op.example.com/")

	if !strings.Contains(msg, "Proyek Diperbarui") {
		t.Errorf("expected Proyek Diperbarui, got:\n%s", msg)
	}
	if !strings.Contains(msg, `href="https://op.example.com/projects/mobile-app"`) {
		t.Errorf("expected project link, got:\n%s", msg)
	}
	if !strings.Contains(msg, "<b>Keaktifan:</b> Aktif") {
		t.Errorf("expected active status, got:\n%s", msg)
	}
}

func TestFormatTimeEntryAndGeneric(t *testing.T) {
	raw := `{
		"action": "time_entry:created",
		"time_entry": {
			"_type": "TimeEntry",
			"id": 9,
			"hours": "PT2H30M",
			"spentOn": "2026-12-10",
			"_links": {
				"workPackage": { "href": "/api/v3/work_packages/55", "title": "Build API" },
				"project": { "title": "Platform" },
				"user": { "title": "Budi" },
				"activity": { "title": "Development" }
			}
		}
	}`

	var ev openproject.WebhookEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	msg := FormatTelegramHTML(ev, "https://op.example.com")
	if !strings.Contains(msg, "2 jam 30 menit") || !strings.Contains(msg, "https://op.example.com/work_packages/55") {
		t.Errorf("unexpected time entry output:\n%s", msg)
	}

	generic := FormatTelegramHTML(openproject.WebhookEvent{Action: "custom:event"}, "")
	if !strings.Contains(generic, "<code>custom:event</code>") {
		t.Errorf("unexpected generic output:\n%s", generic)
	}
}

func TestFormatActivityComment(t *testing.T) {
	raw := `{
		"action": "work_package_comment:internal_comment",
		"activity": {
			"_type": "Activity::Comment",
			"id": 31,
			"internal": true,
			"comment": { "raw": "Catatan internal @Firlan" },
			"_links": {
				"user": { "title": "Reviewer" },
				"workPackage": { "href": "/api/v3/work_packages/88", "title": "Refactor Auth" }
			}
		}
	}`

	var ev openproject.WebhookEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	msg := FormatTelegramHTML(ev, "https://op.example.com")
	for _, want := range []string{
		"Komentar Internal Work Package",
		"https://op.example.com/work_packages/88",
		"#88 Refactor Auth",
		"<b>Penulis:</b> Reviewer",
		"Catatan internal @Firlan",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("formatted activity missing %q\ngot:\n%s", want, msg)
		}
	}
}
