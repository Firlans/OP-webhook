package formatter

import (
	"fmt"
	"html"
	"strings"

	"op-webhook/internal/openproject"
)

const maxDescriptionRunes = 400

// FormatTelegramHTML converts an OpenProject webhook event into an HTML-formatted Telegram message.
func FormatTelegramHTML(event openproject.WebhookEvent, baseURL string) string {
	event.Normalize()
	eventName := event.EventName()
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")

	switch {
	case event.WorkPackage != nil:
		return formatWorkPackage(eventName, event.WorkPackage, baseURL)
	case event.Project != nil:
		return formatProject(eventName, event.Project, baseURL)
	case event.TimeEntry != nil:
		return formatTimeEntry(eventName, event.TimeEntry, baseURL)
	case event.Attachment != nil:
		return formatAttachment(eventName, event.Attachment, baseURL)
	case event.Activity != nil:
		return formatActivity(eventName, event.Activity, baseURL)
	default:
		return formatGeneric(eventName, event.Timestamp)
	}
}

func formatWorkPackage(eventName string, wp *openproject.WorkPackage, baseURL string) string {
	var b strings.Builder

	badge, label := actionBadgeAndLabel(eventName, "Work Package")
	fmt.Fprintf(&b, "%s <b>%s</b>\n", badge, html.EscapeString(label))

	title := fmt.Sprintf("#%d", wp.ID)
	if wp.Links.Type.Title != "" {
		title = fmt.Sprintf("[%s] #%d", wp.Links.Type.Title, wp.ID)
	}
	if wp.Subject != "" {
		title = fmt.Sprintf("%s %s", title, wp.Subject)
	}

	if baseURL != "" && wp.ID > 0 {
		wpURL := fmt.Sprintf("%s/work_packages/%d", baseURL, wp.ID)
		fmt.Fprintf(&b, "\n<a href=\"%s\"><b>%s</b></a>\n", html.EscapeString(wpURL), html.EscapeString(title))
	} else {
		fmt.Fprintf(&b, "\n<b>%s</b>\n", html.EscapeString(title))
	}

	writeField(&b, "Proyek", wp.Links.Project.Title)
	writeField(&b, "Status", wp.Links.Status.Title)
	writeField(&b, "Prioritas", wp.Links.Priority.Title)
	writeField(&b, "Penanggung Jawab", wp.Links.Assignee.Title)
	writeField(&b, "Pembuat", wp.Links.Author.Title)

	if wp.DueDate != "" {
		writeField(&b, "Tenggat", wp.DueDate)
	} else if wp.Date != "" {
		writeField(&b, "Tanggal", wp.Date)
	}

	if wp.PercentageDone != nil {
		writeField(&b, "Progres", fmt.Sprintf("%d%%", *wp.PercentageDone))
	}

	if desc := truncateText(wp.Description.Raw, maxDescriptionRunes); desc != "" {
		fmt.Fprintf(&b, "\n<b>Deskripsi:</b>\n<pre>%s</pre>", html.EscapeString(desc))
	}

	return strings.TrimSpace(b.String())
}

func formatProject(eventName string, p *openproject.Project, baseURL string) string {
	var b strings.Builder

	badge, label := actionBadgeAndLabel(eventName, "Proyek")
	fmt.Fprintf(&b, "%s <b>%s</b>\n", badge, html.EscapeString(label))

	name := p.Name
	if name == "" {
		name = fmt.Sprintf("Project #%d", p.ID)
	}

	slug := p.Identifier
	if slug == "" && p.ID > 0 {
		slug = fmt.Sprintf("%d", p.ID)
	}

	if baseURL != "" && slug != "" {
		projURL := fmt.Sprintf("%s/projects/%s", baseURL, slug)
		fmt.Fprintf(&b, "\n<a href=\"%s\"><b>%s</b></a>\n", html.EscapeString(projURL), html.EscapeString(name))
	} else {
		fmt.Fprintf(&b, "\n<b>%s</b>\n", html.EscapeString(name))
	}

	writeField(&b, "Identifier", p.Identifier)
	writeField(&b, "Status", p.Links.Status.Title)
	writeField(&b, "Parent", p.Links.Parent.Title)
	if p.Active != nil {
		if *p.Active {
			writeField(&b, "Keaktifan", "Aktif")
		} else {
			writeField(&b, "Keaktifan", "Diarsipkan")
		}
	}

	if desc := truncateText(p.Description.Raw, maxDescriptionRunes); desc != "" {
		fmt.Fprintf(&b, "\n<b>Deskripsi:</b>\n<pre>%s</pre>", html.EscapeString(desc))
	}

	return strings.TrimSpace(b.String())
}

func formatTimeEntry(eventName string, te *openproject.TimeEntry, baseURL string) string {
	var b strings.Builder

	badge, label := actionBadgeAndLabel(eventName, "Time Entry")
	fmt.Fprintf(&b, "%s <b>%s</b>\n\n", badge, html.EscapeString(label))

	writeField(&b, "Work Package", te.Links.WorkPackage.Title)
	writeField(&b, "Proyek", te.Links.Project.Title)
	writeField(&b, "Pengguna", te.Links.User.Title)
	writeField(&b, "Aktivitas", te.Links.Activity.Title)
	writeField(&b, "Durasi", formatDuration(te.Hours))
	writeField(&b, "Tanggal", te.SpentOn)

	if comment := truncateText(te.Comment.Raw, maxDescriptionRunes); comment != "" {
		fmt.Fprintf(&b, "\n<b>Catatan:</b>\n<pre>%s</pre>", html.EscapeString(comment))
	}

	if baseURL != "" && te.Links.WorkPackage.Href != "" {
		if wpID := lastPathSegment(te.Links.WorkPackage.Href); wpID != "" {
			wpURL := fmt.Sprintf("%s/work_packages/%s", baseURL, wpID)
			fmt.Fprintf(&b, "\n\n<a href=\"%s\">Buka Work Package</a>", html.EscapeString(wpURL))
		}
	}

	return strings.TrimSpace(b.String())
}

func formatAttachment(eventName string, a *openproject.Attachment, baseURL string) string {
	var b strings.Builder

	badge, label := actionBadgeAndLabel(eventName, "Lampiran")
	fmt.Fprintf(&b, "%s <b>%s</b>\n\n", badge, html.EscapeString(label))

	writeField(&b, "Nama File", a.FileName)
	writeField(&b, "Tipe", a.ContentType)
	if a.FileSize > 0 {
		writeField(&b, "Ukuran", formatBytes(a.FileSize))
	}
	writeField(&b, "Pengunggah", a.Links.Author.Title)
	writeField(&b, "Target", a.Links.Container.Title)

	if baseURL != "" && a.Links.Self.Href != "" {
		url := fmt.Sprintf("%s%s", baseURL, a.Links.Self.Href)
		fmt.Fprintf(&b, "\n<a href=\"%s\">Detail Lampiran</a>", html.EscapeString(url))
	}

	return strings.TrimSpace(b.String())
}

func formatActivity(eventName string, act *openproject.Activity, baseURL string) string {
	var b strings.Builder

	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(eventName)), ".", ":")
	isInternal := act.Internal || strings.HasSuffix(normalized, ":internal_comment")
	if isInternal {
		b.WriteString("🔒 <b>Komentar Internal Work Package</b>\n\n")
	} else {
		b.WriteString("💬 <b>Komentar Work Package</b>\n\n")
	}

	wpTitle := strings.TrimSpace(act.Links.WorkPackage.Title)
	var wpID string
	if act.Links.WorkPackage.Href != "" {
		wpID = lastPathSegment(act.Links.WorkPackage.Href)
	}
	if act.Embedded.WorkPackage != nil {
		if wpTitle == "" {
			wpTitle = act.Embedded.WorkPackage.Subject
		}
		if wpID == "" && act.Embedded.WorkPackage.ID > 0 {
			wpID = fmt.Sprintf("%d", act.Embedded.WorkPackage.ID)
		}
	}

	if wpTitle != "" {
		if baseURL != "" && wpID != "" {
			wpURL := fmt.Sprintf("%s/work_packages/%s", baseURL, wpID)
			fmt.Fprintf(&b, "<b>Work Package:</b> <a href=\"%s\">#%s %s</a>\n", html.EscapeString(wpURL), html.EscapeString(wpID), html.EscapeString(wpTitle))
		} else {
			writeField(&b, "Work Package", wpTitle)
		}
	}

	author := strings.TrimSpace(act.Links.User.Title)
	if author == "" && act.Embedded.User != nil {
		author = act.Embedded.User.Name
	}
	writeField(&b, "Penulis", author)

	if comment := truncateText(act.Comment.Raw, maxDescriptionRunes); comment != "" {
		fmt.Fprintf(&b, "\n<b>Komentar:</b>\n<pre>%s</pre>", html.EscapeString(comment))
	} else if baseURL != "" && wpID != "" && wpTitle == "" {
		wpURL := fmt.Sprintf("%s/work_packages/%s", baseURL, wpID)
		fmt.Fprintf(&b, "\n<a href=\"%s\">Buka Work Package</a>", html.EscapeString(wpURL))
	}

	return strings.TrimSpace(b.String())
}

func formatGeneric(eventName string, timestamp string) string {
	if eventName == "" {
		eventName = "unknown"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🔔 <b>OpenProject Event:</b> <code>%s</code>", html.EscapeString(eventName))
	if timestamp != "" {
		fmt.Fprintf(&b, "\n<b>Waktu:</b> %s", html.EscapeString(timestamp))
	}
	return b.String()
}

func actionBadgeAndLabel(eventName string, entityLabel string) (string, string) {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(eventName)), ".", ":")
	_, action, hasAction := strings.Cut(normalized, ":")
	if !hasAction {
		action = normalized
	}

	switch action {
	case "created":
		return "🆕", entityLabel + " Dibuat"
	case "updated":
		return "✏️", entityLabel + " Diperbarui"
	case "deleted":
		return "🗑️", entityLabel + " Dihapus"
	default:
		if eventName == "" {
			return "🔔", entityLabel
		}
		return "🔔", fmt.Sprintf("%s (%s)", entityLabel, eventName)
	}
}

func writeField(b *strings.Builder, label string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	fmt.Fprintf(b, "<b>%s:</b> %s\n", html.EscapeString(label), html.EscapeString(value))
}

func truncateText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}

func formatDuration(iso string) string {
	trimmed := strings.TrimSpace(iso)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "PT") {
		readable := strings.TrimPrefix(trimmed, "PT")
		readable = strings.ReplaceAll(readable, "H", " jam ")
		readable = strings.ReplaceAll(readable, "M", " menit ")
		readable = strings.ReplaceAll(readable, "S", " detik")
		return strings.TrimSpace(readable)
	}
	return trimmed
}

func formatBytes(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}

func lastPathSegment(href string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(href), "/")
	if trimmed == "" {
		return ""
	}
	idx := strings.LastIndex(trimmed, "/")
	if idx == -1 || idx == len(trimmed)-1 {
		return ""
	}
	return trimmed[idx+1:]
}
