package store_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
	"github.com/diegolanda/learnpath/internal/store"
)

var _ app.Store = (*store.JSONStore)(nil)

func TestLearnerReturnsToASavedProfile(t *testing.T) {
	t.Run("given a learner who saved skills, a goal and a finished step", func(t *testing.T) {
		ctx := context.Background()
		saved := sampleProfile(t, "learner-1")

		t.Run("when the app restarts and loads the profile", func(t *testing.T) {
			t.Run("then the profile has the same content", func(t *testing.T) {
				// arrange
				path := filepath.Join(t.TempDir(), "data", "profiles.json")
				if err := store.NewJSONStore(path).Save(ctx, saved); err != nil {
					t.Fatalf("Save: %v", err)
				}

				// act
				loaded, err := store.NewJSONStore(path).Load(ctx, "learner-1")

				// assert
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if !reflect.DeepEqual(loaded, saved) {
					t.Fatalf("loaded = %+v; want %+v", loaded, saved)
				}
			})

			t.Run("then the file is private to the user and no temp file is left", func(t *testing.T) {
				// arrange
				dir := t.TempDir()
				path := filepath.Join(dir, "profiles.json")
				writeFile(t, path, `{"version":2}`)
				if err := os.Chmod(path, 0o644); err != nil {
					t.Fatalf("chmod: %v", err)
				}

				// act
				err := store.NewJSONStore(path).Save(ctx, saved)

				// assert
				if err != nil {
					t.Fatalf("Save: %v", err)
				}
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Fatalf("stat = %v, %v; want mode 0600", info, err)
				}
				entries, err := os.ReadDir(dir)
				if err != nil || len(entries) != 1 {
					t.Fatalf("dir entries = %v, %v; want only profiles.json", entries, err)
				}
			})
		})

		t.Run("when the learner saves an update", func(t *testing.T) {
			t.Run("then the update replaces the old profile and other profiles stay", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))
				other := sampleProfile(t, "learner-2")
				mustSave(t, s, saved)
				mustSave(t, s, other)
				updated, err := saved.WithSkill(profile.Skill{ID: 52, Level: 4})
				if err != nil {
					t.Fatalf("WithSkill: %v", err)
				}

				// act
				err = s.Save(ctx, updated)

				// assert
				if err != nil {
					t.Fatalf("Save: %v", err)
				}
				if got := mustLoad(t, s, "learner-1"); got.LevelOf(52) != 4 {
					t.Fatalf("learner-1 Go level = %d; want 4", got.LevelOf(52))
				}
				if got := mustLoad(t, s, "learner-2"); got.LevelOf(52) != 2 {
					t.Fatalf("learner-2 Go level = %d; want 2", got.LevelOf(52))
				}
			})
		})
	})
}

func TestLearnerOpensAProfileThatDoesNotExist(t *testing.T) {
	t.Run("given a store", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when the file has a version but no profiles", func(t *testing.T) {
			t.Run("then the profile is not found", func(t *testing.T) {
				// arrange
				path := filepath.Join(t.TempDir(), "profiles.json")
				writeFile(t, path, `{"version":2}`)
				s := store.NewJSONStore(path)

				// act
				_, err := s.Load(ctx, "learner-1")

				// assert
				if !errors.Is(err, app.ErrProfileNotFound) {
					t.Fatalf("Load error = %v; want %v", err, app.ErrProfileNotFound)
				}
			})
		})

		t.Run("when no file exists yet", func(t *testing.T) {
			t.Run("then the profile is not found", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))

				// act
				_, err := s.Load(ctx, "learner-1")

				// assert
				if !errors.Is(err, app.ErrProfileNotFound) {
					t.Fatalf("Load error = %v; want %v", err, app.ErrProfileNotFound)
				}
			})
		})

		t.Run("when the file holds only other learners", func(t *testing.T) {
			t.Run("then the profile is not found", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))
				mustSave(t, s, sampleProfile(t, "learner-2"))

				// act
				_, err := s.Load(ctx, "learner-1")

				// assert
				if !errors.Is(err, app.ErrProfileNotFound) {
					t.Fatalf("Load error = %v; want %v", err, app.ErrProfileNotFound)
				}
			})
		})
	})
}

func TestLearnerChangesAProfileFromTwoTabs(t *testing.T) {
	t.Run("given a learner with no saved profile", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when the first change arrives", func(t *testing.T) {
			t.Run("then the store starts from a new profile with that id", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))

				// act
				got, err := s.Update(ctx, "learner-1", func(p profile.Profile) (profile.Profile, error) {
					return p.MarkDone(52, profile.LevelGuided)
				})

				// assert
				if err != nil {
					t.Fatalf("Update: %v", err)
				}
				if loaded := mustLoad(t, s, "learner-1"); !reflect.DeepEqual(loaded, got) || loaded.ID != "learner-1" || loaded.ReachedLevel(52) != profile.LevelGuided {
					t.Fatalf("loaded = %+v; want new profile with Go done", loaded)
				}
			})
		})

		t.Run("when ten tabs each mark a different step done at the same time", func(t *testing.T) {
			t.Run("then no change is lost", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))
				steps := []skills.ID{5, 7, 9, 13, 14, 17, 19, 21, 22, 23}
				var wg sync.WaitGroup
				errs := make(chan error, len(steps))

				// act
				for _, step := range steps {
					wg.Add(1)
					go func() {
						defer wg.Done()
						_, err := s.Update(ctx, "learner-1", func(p profile.Profile) (profile.Profile, error) {
							return p.MarkDone(step, profile.LevelGuided)
						})
						errs <- err
					}()
				}
				wg.Wait()
				close(errs)

				// assert
				for err := range errs {
					if err != nil {
						t.Fatalf("Update: %v", err)
					}
				}
				loaded := mustLoad(t, s, "learner-1")
				for _, step := range steps {
					if loaded.ReachedLevel(step) != profile.LevelGuided {
						t.Fatalf("step %d lost; done = %v", step, loaded.Done)
					}
				}
			})
		})

		t.Run("when the change fails", func(t *testing.T) {
			t.Run("then nothing is written", func(t *testing.T) {
				// arrange
				path := filepath.Join(t.TempDir(), "profiles.json")
				s := store.NewJSONStore(path)
				refused := errors.New("learner canceled")

				// act
				_, err := s.Update(ctx, "learner-1", func(p profile.Profile) (profile.Profile, error) {
					return p, refused
				})

				// assert
				if !errors.Is(err, refused) {
					t.Fatalf("Update error = %v; want %v", err, refused)
				}
				if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("store file exists after a failed change: %v", statErr)
				}
			})
		})

		t.Run("when the change returns a profile with another id", func(t *testing.T) {
			t.Run("then the store refuses it", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))

				// act
				_, err := s.Update(ctx, "learner-1", func(profile.Profile) (profile.Profile, error) {
					return profile.New("someone-else"), nil
				})

				// assert
				if !errors.Is(err, store.ErrProfileIDDiffer) {
					t.Fatalf("Update error = %v; want %v", err, store.ErrProfileIDDiffer)
				}
			})
		})
	})
}

func TestLearnerDeletesTheirData(t *testing.T) {
	t.Run("given two saved learners", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when one learner deletes their profile", func(t *testing.T) {
			t.Run("then it is gone and the other stays", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))
				mustSave(t, s, sampleProfile(t, "learner-1"))
				mustSave(t, s, sampleProfile(t, "learner-2"))

				// act
				err := s.Delete(ctx, "learner-1")

				// assert
				if err != nil {
					t.Fatalf("Delete: %v", err)
				}
				if _, err := s.Load(ctx, "learner-1"); !errors.Is(err, app.ErrProfileNotFound) {
					t.Fatalf("Load after delete error = %v; want %v", err, app.ErrProfileNotFound)
				}
				mustLoad(t, s, "learner-2")
			})
		})

		t.Run("when a learner who was never saved deletes", func(t *testing.T) {
			t.Run("then the profile is not found", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))

				// act
				err := s.Delete(ctx, "learner-9")

				// assert
				if !errors.Is(err, app.ErrProfileNotFound) {
					t.Fatalf("Delete error = %v; want %v", err, app.ErrProfileNotFound)
				}
			})
		})
	})
}

func TestLearnerReturnsAfterTheFileWasDamaged(t *testing.T) {
	t.Run("given a store file that was damaged or edited by hand", func(t *testing.T) {
		ctx := context.Background()
		cases := []struct {
			name string
			file string
			want error
		}{
			{name: "it is not JSON", file: `{"version":2,"profiles":`, want: store.ErrCorruptStore},
			{name: "it has an unknown version", file: `{"version":9,"profiles":{}}`, want: store.ErrUnknownVersion},
			{name: "it is a version 1 file with done steps as a list", file: `{"version":1,"profiles":{"learner-1":{"id":"learner-1","done":[52]}}}`, want: store.ErrUnknownVersion},
			{name: "a profile has a level above 5", file: `{"version":2,"profiles":{"learner-1":{"id":"learner-1","skills":[{"id":52,"level":9}]}}}`, want: profile.ErrLevelOutOfRange},
			{name: "a done step has level 0", file: `{"version":2,"profiles":{"learner-1":{"id":"learner-1","done":{"52":0}}}}`, want: profile.ErrLevelOutOfRange},
			{name: "a key does not match the profile id", file: `{"version":2,"profiles":{"learner-1":{"id":"someone-else"}}}`, want: store.ErrProfileIDDiffer},
			{name: "a profile has an empty id", file: `{"version":2,"profiles":{"":{"id":""}}}`, want: store.ErrEmptyID},
		}
		for _, tc := range cases {
			t.Run("when "+tc.name, func(t *testing.T) {
				t.Run("then load fails and save does not overwrite the file", func(t *testing.T) {
					// arrange
					path := filepath.Join(t.TempDir(), "profiles.json")
					writeFile(t, path, tc.file)
					s := store.NewJSONStore(path)

					// act
					_, loadErr := s.Load(ctx, "learner-1")
					saveErr := s.Save(ctx, sampleProfile(t, "learner-2"))

					// assert
					if !errors.Is(loadErr, tc.want) || !errors.Is(saveErr, tc.want) {
						t.Fatalf("Load error = %v, Save error = %v; want %v", loadErr, saveErr, tc.want)
					}
					if got := readFile(t, path); got != tc.file {
						t.Fatalf("file changed to %q", got)
					}
				})
			})
		}
	})
}

func TestLearnerSavesAnInvalidProfile(t *testing.T) {
	t.Run("given a profile that is not valid", func(t *testing.T) {
		ctx := context.Background()
		cases := []struct {
			name string
			p    profile.Profile
			want error
		}{
			{name: "it has no id", p: profile.New("  "), want: store.ErrEmptyID},
			{name: "it lists a skill twice", p: profile.Profile{ID: "learner-1", Skills: []profile.Skill{{ID: 52, Level: 1}, {ID: 52, Level: 2}}}, want: profile.ErrDuplicateSkill},
		}
		for _, tc := range cases {
			t.Run("when "+tc.name, func(t *testing.T) {
				t.Run("then save fails and writes no file", func(t *testing.T) {
					// arrange
					path := filepath.Join(t.TempDir(), "profiles.json")
					s := store.NewJSONStore(path)

					// act
					err := s.Save(ctx, tc.p)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("Save error = %v; want %v", err, tc.want)
					}
					if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
						t.Fatalf("store file exists after a failed save: %v", statErr)
					}
				})
			})
		}
	})
}

func TestLearnerLeavesBeforeTheSaveFinishes(t *testing.T) {
	t.Run("given a canceled request", func(t *testing.T) {
		t.Run("when the app saves or loads", func(t *testing.T) {
			t.Run("then both stop with the cancel error", func(t *testing.T) {
				// arrange
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))

				// act
				saveErr := s.Save(ctx, sampleProfile(t, "learner-1"))
				_, loadErr := s.Load(ctx, "learner-1")

				// assert
				if !errors.Is(saveErr, context.Canceled) || !errors.Is(loadErr, context.Canceled) {
					t.Fatalf("errors = %v, %v; want context.Canceled", saveErr, loadErr)
				}
			})
		})
	})
}

func TestManyLearnersSaveAtTheSameTime(t *testing.T) {
	t.Run("given one store shared by many learners", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when twenty learners save at the same time", func(t *testing.T) {
			t.Run("then every profile can be loaded", func(t *testing.T) {
				// arrange
				s := store.NewJSONStore(filepath.Join(t.TempDir(), "profiles.json"))
				const learners = 20
				var wg sync.WaitGroup
				errs := make(chan error, learners)

				// act
				for i := range learners {
					wg.Add(1)
					go func() {
						defer wg.Done()
						errs <- s.Save(ctx, profile.New(fmt.Sprintf("learner-%d", i)))
					}()
				}
				wg.Wait()
				close(errs)

				// assert
				for err := range errs {
					if err != nil {
						t.Fatalf("Save: %v", err)
					}
				}
				for i := range learners {
					mustLoad(t, s, fmt.Sprintf("learner-%d", i))
				}
			})
		})
	})
}

func sampleProfile(t *testing.T, id string) profile.Profile {
	t.Helper()
	golang, docker := skills.ID(52), skills.ID(13)
	goal, err := profile.NewGoal(profile.GoalStack, "Backend in Go", []profile.Target{profile.TargetAtDefaultLevel(golang)})
	if err != nil {
		t.Fatalf("NewGoal: %v", err)
	}
	p, err := profile.New(id).WithSkill(profile.Skill{ID: golang, Level: 2, Years: 1})
	if err != nil {
		t.Fatalf("WithSkill: %v", err)
	}
	p, err = p.WithGoal(goal)
	if err != nil {
		t.Fatalf("WithGoal: %v", err)
	}
	next, err := p.WithOverrides(profile.Overrides{}.Add(docker)).MarkDone(golang, profile.LevelGuided)
	if err != nil {
		t.Fatalf("mark done: %v", err)
	}
	return next
}

func mustSave(t *testing.T, s *store.JSONStore, p profile.Profile) {
	t.Helper()
	if err := s.Save(context.Background(), p); err != nil {
		t.Fatalf("Save %q: %v", p.ID, err)
	}
}

func mustLoad(t *testing.T, s *store.JSONStore, id string) profile.Profile {
	t.Helper()
	p, err := s.Load(context.Background(), id)
	if err != nil {
		t.Fatalf("Load %q: %v", id, err)
	}
	return p
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store file: %v", err)
	}
	return string(data)
}
