package openproject

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsActor reports whether the top-level webhook actor matches any configured user ID or name.
func (e WebhookEvent) IsActor(userIDs, userNames []string) bool {
	if len(userIDs) == 0 && len(userNames) == 0 {
		return true
	}
	return userMatches(e.Actor, userIDs, userNames)
}

// MatchesUser reports whether the webhook event involves any of the configured OpenProject user IDs or names.
// When both userIDs and userNames are empty, it returns true.
func (e WebhookEvent) MatchesUser(userIDs, userNames []string) bool {
	if len(userIDs) == 0 && len(userNames) == 0 {
		return true
	}

	e.Normalize()

	if e.WorkPackage != nil && workPackageMatches(e.WorkPackage, userIDs, userNames) {
		return true
	}
	if e.Activity != nil && activityMatches(e.Activity, userIDs, userNames) {
		return true
	}
	if e.TimeEntry != nil && timeEntryMatches(e.TimeEntry, userIDs, userNames) {
		return true
	}
	if e.Attachment != nil && attachmentMatches(e.Attachment, userIDs, userNames) {
		return true
	}
	if e.Project != nil && textMentionsUser(e.Project.Description, userIDs, userNames) {
		return true
	}

	return false
}

func workPackageMatches(wp *WorkPackage, userIDs, userNames []string) bool {
	if wp == nil {
		return false
	}

	links := []Link{wp.Links.Assignee, wp.Links.Responsible, wp.Links.Author}
	for _, l := range links {
		if linkMatches(l, userIDs, userNames) {
			return true
		}
	}

	users := []*User{wp.Embedded.Assignee, wp.Embedded.Responsible, wp.Embedded.Author}
	for _, u := range users {
		if userMatches(u, userIDs, userNames) {
			return true
		}
	}

	if watchersMatch(wp.Links.Watchers, userIDs, userNames) || watchersMatch(wp.Embedded.Watchers, userIDs, userNames) {
		return true
	}

	return textMentionsUser(wp.Description, userIDs, userNames)
}

func activityMatches(act *Activity, userIDs, userNames []string) bool {
	if act == nil {
		return false
	}
	if linkMatches(act.Links.User, userIDs, userNames) || userMatches(act.Embedded.User, userIDs, userNames) {
		return true
	}
	if textMentionsUser(act.Comment, userIDs, userNames) {
		return true
	}
	return workPackageMatches(act.Embedded.WorkPackage, userIDs, userNames)
}

func timeEntryMatches(te *TimeEntry, userIDs, userNames []string) bool {
	if te == nil {
		return false
	}
	if linkMatches(te.Links.User, userIDs, userNames) || userMatches(te.Embedded.User, userIDs, userNames) {
		return true
	}
	if textMentionsUser(te.Comment, userIDs, userNames) {
		return true
	}
	return workPackageMatches(te.Embedded.WorkPackage, userIDs, userNames)
}

func attachmentMatches(a *Attachment, userIDs, userNames []string) bool {
	if a == nil {
		return false
	}
	if linkMatches(a.Links.Author, userIDs, userNames) || userMatches(a.Embedded.Author, userIDs, userNames) {
		return true
	}
	if textMentionsUser(a.Description, userIDs, userNames) {
		return true
	}
	if len(a.Embedded.Container) > 0 && string(a.Embedded.Container) != "null" {
		var meta struct {
			Type string `json:"_type"`
		}
		if json.Unmarshal(a.Embedded.Container, &meta) == nil && meta.Type == "WorkPackage" {
			var wp WorkPackage
			if json.Unmarshal(a.Embedded.Container, &wp) == nil {
				return workPackageMatches(&wp, userIDs, userNames)
			}
		}
	}
	return false
}

func watchersMatch(raw json.RawMessage, userIDs, userNames []string) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}

	var users []User
	if json.Unmarshal(raw, &users) == nil && len(users) > 0 {
		for i := range users {
			if userMatches(&users[i], userIDs, userNames) {
				return true
			}
		}
	}

	var links []Link
	if json.Unmarshal(raw, &links) == nil && len(links) > 0 {
		for _, l := range links {
			if linkMatches(l, userIDs, userNames) {
				return true
			}
		}
	}

	var collection struct {
		Embedded struct {
			Elements []User `json:"elements"`
		} `json:"_embedded"`
	}
	if json.Unmarshal(raw, &collection) == nil {
		for i := range collection.Embedded.Elements {
			if userMatches(&collection.Embedded.Elements[i], userIDs, userNames) {
				return true
			}
		}
	}

	return false
}

func userMatches(u *User, userIDs, userNames []string) bool {
	if u == nil {
		return false
	}
	if u.ID > 0 {
		idStr := strconv.FormatInt(u.ID, 10)
		for _, targetID := range userIDs {
			if strings.TrimSpace(targetID) == idStr {
				return true
			}
		}
	}
	if linkMatches(u.Links.Self, userIDs, userNames) {
		return true
	}
	return anyNameMatches([]string{u.Name, u.Login, u.Email}, userNames)
}

func linkMatches(l Link, userIDs, userNames []string) bool {
	if uid := extractUserID(l.Href); uid != "" {
		for _, targetID := range userIDs {
			if strings.TrimSpace(targetID) == uid {
				return true
			}
		}
	}
	return anyNameMatches([]string{l.Title}, userNames)
}

func anyNameMatches(fields []string, userNames []string) bool {
	for _, field := range fields {
		trimmed := strings.TrimSpace(field)
		if trimmed == "" {
			continue
		}
		for _, candidate := range userNames {
			c := strings.TrimSpace(candidate)
			if c == "" {
				continue
			}
			if strings.EqualFold(trimmed, c) || containsWordFold(trimmed, c) {
				return true
			}
		}
	}
	return false
}

func extractUserID(href string) string {
	clean := strings.TrimSpace(href)
	if clean == "" {
		return ""
	}
	if i := strings.IndexAny(clean, "?#"); i >= 0 {
		clean = clean[:i]
	}
	clean = strings.TrimRight(clean, "/")
	parts := strings.Split(clean, "/")
	if len(parts) < 2 {
		return ""
	}
	if !strings.EqualFold(parts[len(parts)-2], "users") {
		return ""
	}
	id := strings.TrimSpace(parts[len(parts)-1])
	if id == "" {
		return ""
	}
	for _, r := range id {
		if !unicode.IsDigit(r) {
			return ""
		}
	}
	return id
}

func textMentionsUser(ft FormattableText, userIDs, userNames []string) bool {
	texts := []string{ft.Raw, ft.HTML}
	for _, text := range texts {
		if strings.TrimSpace(text) == "" {
			continue
		}
		for _, id := range userIDs {
			trimmedID := strings.TrimSpace(id)
			if trimmedID != "" && containsUserIDMention(text, trimmedID) {
				return true
			}
		}
		for _, name := range userNames {
			trimmedName := strings.TrimSpace(name)
			if trimmedName != "" && containsMentionFold(text, trimmedName) {
				return true
			}
		}
	}
	return false
}

func containsUserIDMention(text, id string) bool {
	lower := strings.ToLower(text)

	// Match /users/<id> path references in links or hover card URLs.
	userPath := "/users/" + strings.ToLower(id)
	offset := 0
	for {
		idx := strings.Index(lower[offset:], userPath)
		if idx < 0 {
			break
		}
		end := offset + idx + len(userPath)
		if end == len(lower) {
			return true
		}
		nextRune, _ := utf8.DecodeRuneInString(lower[end:])
		if !unicode.IsDigit(nextRune) {
			return true
		}
		offset = end
	}

	// Match <mention ... data-id="<id>" ...> tags when data-type is "user" (or unspecified).
	offset = 0
	for {
		start := strings.Index(lower[offset:], "<mention")
		if start < 0 {
			break
		}
		tagStart := offset + start
		endRel := strings.IndexByte(lower[tagStart:], '>')
		if endRel < 0 {
			break
		}
		tag := lower[tagStart : tagStart+endRel+1]
		if hasMentionID(tag, strings.ToLower(id)) {
			return true
		}
		offset = tagStart + endRel + 1
	}

	return false
}

func hasMentionID(tag, id string) bool {
	if strings.Contains(tag, `data-type="`) && !strings.Contains(tag, `data-type="user"`) {
		return false
	}
	if strings.Contains(tag, `data-type='`) && !strings.Contains(tag, `data-type='user'`) {
		return false
	}
	return strings.Contains(tag, `data-id="`+id+`"`) || strings.Contains(tag, `data-id='`+id+`'`)
}

func containsMentionFold(haystack, needle string) bool {
	if strings.TrimSpace(needle) == "" {
		return false
	}
	return containsBoundedFold(haystack, "@"+needle)
}

func containsWordFold(haystack, needle string) bool {
	return containsBoundedFold(haystack, needle)
}

func containsBoundedFold(haystack, needle string) bool {
	lowerHaystack := strings.ToLower(haystack)
	lowerNeedle := strings.ToLower(needle)
	if lowerNeedle == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(lowerHaystack[offset:], lowerNeedle)
		if idx < 0 {
			return false
		}
		absStart := offset + idx
		absEnd := absStart + len(lowerNeedle)

		beforeOK := absStart == 0
		if !beforeOK {
			prev, _ := utf8.DecodeLastRuneInString(lowerHaystack[:absStart])
			beforeOK = !isWordRune(prev)
		}

		afterOK := absEnd == len(lowerHaystack)
		if !afterOK {
			next, _ := utf8.DecodeRuneInString(lowerHaystack[absEnd:])
			afterOK = !isWordRune(next)
		}

		if beforeOK && afterOK {
			return true
		}
		offset = absStart + 1
	}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
