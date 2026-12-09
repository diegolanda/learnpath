package web_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestClientLooksUpSkillIDsBeforeCallingTheAPI(t *testing.T) {
	t.Run("given a script that knows skill names but not ids", func(t *testing.T) {
		t.Run("when it reads the skill catalog", func(t *testing.T) {
			t.Run("then each skill has its id, name and prerequisite id in snake_case", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.api(http.MethodGet, "/api/skills", "")

				// assert
				var got []struct {
					ID       int    `json:"id"`
					Name     string `json:"name"`
					ParentID *int   `json:"parent_id"`
				}
				if err := json.Unmarshal([]byte(res.body), &got); err != nil || res.code != http.StatusOK {
					t.Fatalf("catalog = %d %s; want a JSON list", res.code, res.body)
				}
				golang, express := s.id("Golang"), s.id("Express.js")
				parent := map[string]int{}
				for _, sk := range got {
					if sk.ParentID == nil {
						t.Fatalf("skill %q has no parent_id field", sk.Name)
					}
					if int(golang) == sk.ID || int(express) == sk.ID {
						parent[sk.Name] = *sk.ParentID
					}
				}
				if len(got) < 100 || parent["Golang"] != 0 || parent["Express.js"] != int(s.id("Node.js")) {
					t.Fatalf("catalog has %d skills, parents %v; want the full catalog, Golang as a root, Express.js under Node.js", len(got), parent)
				}
			})
		})
	})
}
