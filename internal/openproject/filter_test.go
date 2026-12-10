package openproject

import (
	"encoding/json"
	"testing"
)

func TestMatchesUserDisabledWhenEmpty(t *testing.T) {
	ev := WebhookEvent{Action: "work_package:created"}
	if !ev.MatchesUser(nil, nil) {
		t.Fatal("expected empty filter to match any event")
	}
}

func TestMatchesUserWorkPackageRolesAndMentions(t *testing.T) {
	tests := []struct {
		name      string
		payload   string
		userIDs   []string
		userNames []string
		want      bool
	}{
		{
			name: "assignee matched by user ID",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 99,
					"_links": {
						"assignee": { "href": "/api/v3/users/5", "title": "Firlan Ramadhan" }
					}
				}
			}`,
			userIDs: []string{"5"},
			want:    true,
		},
		{
			name: "work package ID does not match user ID",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 5,
					"_links": {
						"self": { "href": "/api/v3/work_packages/5" },
						"assignee": { "href": "/api/v3/users/12", "title": "Budi" }
					}
				}
			}`,
			userIDs: []string{"5"},
			want:    false,
		},
		{
			name: "responsible matched by first name",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 10,
					"_links": {
						"responsible": { "href": "/api/v3/users/8", "title": "Firlan Ramadhan" }
					}
				}
			}`,
			userNames: []string{"Firlan"},
			want:      true,
		},
		{
			name: "word boundary prevents partial name false positive",
			payload: `{
				"action": "work_package:created",
				"work_package": {
					"_type": "WorkPackage",
					"id": 11,
					"_links": {
						"assignee": { "href": "/api/v3/users/20", "title": "Alicia" }
					}
				}
			}`,
			userNames: []string{"Ali"},
			want:      false,
		},
		{
			name: "watcher matched in embedded HAL collection",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 12,
					"_embedded": {
						"watchers": {
							"_embedded": {
								"elements": [
									{ "_type": "User", "id": 5, "name": "Firlan" }
								]
							}
						}
					}
				}
			}`,
			userIDs: []string{"5"},
			want:    true,
		},
		{
			name: "mention in description HTML by data-id",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 13,
					"description": {
						"html": "<p>Tolong cek <mention class=\"mention\" data-id=\"5\" data-type=\"user\">@Firlan</mention></p>"
					}
				}
			}`,
			userIDs: []string{"5"},
			want:    true,
		},
		{
			name: "work package mention data-type is ignored for user ID",
			payload: `{
				"action": "work_package:updated",
				"work_package": {
					"_type": "WorkPackage",
					"id": 14,
					"description": {
						"html": "<p>Lihat <mention class=\"mention\" data-id=\"5\" data-type=\"work_package\">#5</mention></p>"
					}
				}
			}`,
			userIDs: []string{"5"},
			want:    false,
		},
		{
			name: "email address does not trigger @mention match",
			payload: `{
				"action": "work_package:created",
				"work_package": {
					"_type": "WorkPackage",
					"id": 15,
					"description": {
						"raw": "Hubungi info@firlan.com untuk detail"
					}
				}
			}`,
			userNames: []string{"firlan"},
			want:      false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var ev WebhookEvent
			if err := json.Unmarshal([]byte(tc.payload), &ev); err != nil {
				t.Fatalf("unmarshal payload: %v", err)
			}
			if got := ev.MatchesUser(tc.userIDs, tc.userNames); got != tc.want {
				t.Errorf("MatchesUser() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchesUserActivityTimeEntryAndAttachment(t *testing.T) {
	commentOnMyTask := `{
		"action": "work_package_comment:comment",
		"activity": {
			"_type": "Activity::Comment",
			"id": 77,
			"comment": { "raw": "Sudah diuji" },
			"_links": {
				"user": { "href": "/api/v3/users/99", "title": "Reviewer" }
			},
			"_embedded": {
				"workPackage": {
					"_type": "WorkPackage",
					"id": 42,
					"_links": {
						"assignee": { "href": "/api/v3/users/5", "title": "Firlan" }
					}
				}
			}
		}
	}`
	var actEv WebhookEvent
	if err := json.Unmarshal([]byte(commentOnMyTask), &actEv); err != nil {
		t.Fatalf("unmarshal activity: %v", err)
	}
	if !actEv.MatchesUser([]string{"5"}, nil) {
		t.Errorf("expected comment on assigned work package to match user")
	}

	mentionInComment := `{
		"action": "work_package_comment:internal_comment",
		"activity": {
			"_type": "Activity::Comment",
			"id": 78,
			"comment": { "raw": "Halo @Firlan mohon review" },
			"_links": {
				"user": { "href": "/api/v3/users/99", "title": "Reviewer" }
			}
		}
	}`
	var mentionEv WebhookEvent
	if err := json.Unmarshal([]byte(mentionInComment), &mentionEv); err != nil {
		t.Fatalf("unmarshal mention activity: %v", err)
	}
	if !mentionEv.MatchesUser(nil, []string{"Firlan"}) {
		t.Errorf("expected @mention in comment to match user")
	}

	timeEntry := `{
		"action": "time_entry:created",
		"time_entry": {
			"_type": "TimeEntry",
			"id": 3,
			"_links": {
				"user": { "href": "/api/v3/users/5", "title": "Firlan" }
			}
		}
	}`
	var teEv WebhookEvent
	if err := json.Unmarshal([]byte(timeEntry), &teEv); err != nil {
		t.Fatalf("unmarshal time entry: %v", err)
	}
	if !teEv.MatchesUser([]string{"5"}, nil) {
		t.Errorf("expected time entry user to match")
	}

	attachmentOnMyTask := `{
		"action": "attachment:created",
		"attachment": {
			"_type": "Attachment",
			"id": 4,
			"_links": {
				"author": { "href": "/api/v3/users/99", "title": "Uploader" }
			},
			"_embedded": {
				"container": {
					"_type": "WorkPackage",
					"id": 42,
					"_links": {
						"author": { "href": "/api/v3/users/5", "title": "Firlan" }
					}
				}
			}
		}
	}`
	var attEv WebhookEvent
	if err := json.Unmarshal([]byte(attachmentOnMyTask), &attEv); err != nil {
		t.Fatalf("unmarshal attachment: %v", err)
	}
	if !attEv.MatchesUser([]string{"5"}, nil) {
		t.Errorf("expected attachment on user's work package to match")
	}
}

func TestIsActor(t *testing.T) {
	raw := `{
		"action": "work_package:updated",
		"actor": {
			"_type": "User",
			"id": 5,
			"name": "Firlan Ramadhan",
			"login": "firlan",
			"_links": { "self": { "href": "/api/v3/users/5" } }
		}
	}`
	var ev WebhookEvent
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !ev.IsActor([]string{"5"}, nil) {
		t.Errorf("expected IsActor to match by ID")
	}
	if !ev.IsActor(nil, []string{"firlan"}) {
		t.Errorf("expected IsActor to match by login")
	}
	if ev.IsActor([]string{"99"}, []string{"Budi"}) {
		t.Errorf("expected IsActor not to match unrelated user")
	}
}

