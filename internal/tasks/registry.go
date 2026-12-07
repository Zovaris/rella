package tasks

// Task is one cleanup action exposed by rella.
type Task struct {
	ID          string
	Name        string
	Description string
}

var Registry = []Task{
	{ID: "go", Name: "Go build cache", Description: "go clean -cache -testcache"},
	{ID: "rust", Name: "Rust cache", Description: "idle target/ dirs + ~/.cargo/registry/cache"},
	{ID: "node", Name: "node_modules", Description: "idle projects with a lockfile"},
	{ID: "brew", Name: "Homebrew", Description: "brew cleanup -s"},
	{ID: "pnpm", Name: "pnpm store", Description: "pnpm store prune"},
}

// Preset is a named subset of tasks: picking it leaves only the schedule to choose.
type Preset struct {
	Name        string
	Description string
	Tasks       []string
}

var Presets = []Preset{
	{Name: "all", Description: "All cleanup tasks", Tasks: KnownIDs()},
	{Name: "go-rust", Description: "Go and Rust caches", Tasks: []string{"go", "rust"}},
	{Name: "rust", Description: "Rust cache only", Tasks: []string{"rust"}},
	{Name: "go", Description: "Go build cache only", Tasks: []string{"go"}},
	{Name: "quick", Description: "Go, Homebrew and pnpm", Tasks: []string{"go", "brew", "pnpm"}},
	{Name: "node", Description: "node_modules only", Tasks: []string{"node"}},
}

func KnownIDs() []string {
	ids := make([]string, 0, len(Registry))
	for _, t := range Registry {
		ids = append(ids, t.ID)
	}
	return ids
}

func IsKnown(id string) bool {
	for _, t := range Registry {
		if t.ID == id {
			return true
		}
	}
	return false
}

func PresetByName(name string) (Preset, bool) {
	for _, p := range Presets {
		if p.Name == name {
			return p, true
		}
	}
	return Preset{}, false
}
