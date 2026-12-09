package github

import (
	"fmt"
	"path"
	"strings"

	"github.com/diegolanda/learnpath/internal/skills"
)

var languageSkills = map[string]string{
	"Go":               "Golang",
	"TypeScript":       "TypeScript",
	"JavaScript":       "JavaScript",
	"Python":           "Python",
	"Jupyter Notebook": "Python",
	"Java":             "Java",
	"Kotlin":           "Kotlin",
	"PHP":              "PHP",
	"C#":               "C#",
	"C++":              "C++",
	"Dart":             "Dart",
	"Swift":            "iOS",
	"HTML":             "HTML",
	"CSS":              "CSS",
	"SCSS":             "CSS",
	"Vue":              "Vue.js",
	"Shell":            "Bash",
	"HCL":              "Terraform",
	"Dockerfile":       "Docker",
	"PLpgSQL":          "PostgreSQL",
	"TSQL":             "MSSQL",
}

var fileSkills = map[string]string{
	"go.mod":             "Golang",
	"package.json":       "Node.js",
	"requirements.txt":   "Python",
	"pyproject.toml":     "Python",
	"dockerfile":         "Docker",
	"docker-compose.yml": "Docker",
	"compose.yaml":       "Docker",
	"pom.xml":            "Java",
	"build.gradle":       "Java",
	"build.gradle.kts":   "Kotlin",
	"composer.json":      "PHP",
	"pubspec.yaml":       "Flutter",
	"angular.json":       "Angular",
	"chart.yaml":         "Kubernetes",
	"jenkinsfile":        "Jenkins",
	".gitlab-ci.yml":     "GitLab",
	workflowsDir:         "GitHub Actions",
}

const workflowsDir = ".github/workflows/"

var filePrefixSkills = map[string]string{
	"next.config.":       "Next.js",
	"vite.config.":       "Vite",
	"tailwind.config.":   "Tailwind",
	"playwright.config.": "Playwright",
	"cypress.config.":    "Cypress",
	"jest.config.":       "Jest",
}

var npmSkills = map[string]string{
	"react":              "React.js",
	"react-dom":          "React.js",
	"next":               "Next.js",
	"express":            "Express.js",
	"@nestjs/core":       "Nest.js",
	"vue":                "Vue.js",
	"@angular/core":      "Angular",
	"react-native":       "React Native",
	"jest":               "Jest",
	"cypress":            "Cypress",
	"@playwright/test":   "Playwright",
	"tailwindcss":        "Tailwind",
	"vite":               "Vite",
	"graphql":            "GraphQL",
	"typescript":         "TypeScript",
	"jquery":             "jQuery",
	"bootstrap":          "Bootstrap",
	"mongoose":           "MongoDB",
	"mongodb":            "MongoDB",
	"pg":                 "PostgreSQL",
	"mysql2":             "MySQL",
	"redis":              "Redis",
	"ioredis":            "Redis",
	"firebase":           "Firebase",
	"jsonwebtoken":       "JWT",
	"openai":             "OpenAI API",
	"langchain":          "LangChain",
	"selenium-webdriver": "Selenium",
}

var pythonSkills = map[string]string{
	"django":          "Django",
	"flask":           "Flask",
	"fastapi":         "FastAPI",
	"pandas":          "Pandas",
	"numpy":           "NumPy",
	"langchain":       "LangChain",
	"openai":          "OpenAI API",
	"scikit-learn":    "Machine Learning",
	"torch":           "Machine Learning",
	"tensorflow":      "Machine Learning",
	"psycopg2":        "PostgreSQL",
	"psycopg2-binary": "PostgreSQL",
	"redis":           "Redis",
	"selenium":        "Selenium",
	"playwright":      "Playwright",
}

var skippedDirs = []string{"node_modules/", "vendor/", "dist/", "build/", ".venv/", "venv/", "third_party/"}

var codeExtensions = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".py": true, ".java": true, ".kt": true,
	".cs": true, ".php": true, ".rb": true, ".dart": true, ".swift": true, ".cpp": true, ".c": true, ".rs": true, ".vue": true,
}

type catalogMap struct {
	language map[string]skills.ID
	file     map[string]skills.ID
	prefix   map[string]skills.ID
	npm      map[string]skills.ID
	python   map[string]skills.ID
}

func newCatalogMap(graph *skills.Graph) (catalogMap, error) {
	var m catalogMap
	var err error
	for _, table := range []struct {
		into *map[string]skills.ID
		from map[string]string
	}{
		{&m.language, languageSkills},
		{&m.file, fileSkills},
		{&m.prefix, filePrefixSkills},
		{&m.npm, npmSkills},
		{&m.python, pythonSkills},
	} {
		if *table.into, err = resolve(graph, table.from); err != nil {
			return catalogMap{}, err
		}
	}
	return m, nil
}

func resolve(graph *skills.Graph, names map[string]string) (map[string]skills.ID, error) {
	ids := make(map[string]skills.ID, len(names))
	for key, name := range names {
		skill, ok := graph.FindByName(name)
		if !ok {
			return nil, fmt.Errorf("GitHub mapping %q → %q: skill is not in the catalog", key, name)
		}
		ids[key] = skill.ID
	}
	return ids, nil
}

func (m catalogMap) filesToSkills(paths []string) []skills.ID {
	var found []skills.ID
	for _, p := range paths {
		if skipped(p) {
			continue
		}
		if id, ok := m.fileSkill(p); ok {
			found = append(found, id)
		}
	}
	return found
}

func (m catalogMap) fileSkill(p string) (skills.ID, bool) {
	base := strings.ToLower(path.Base(p))
	if id, ok := m.file[base]; ok {
		return id, true
	}
	if strings.HasPrefix(base, "dockerfile") {
		return m.file["dockerfile"], true
	}
	if strings.HasPrefix(p, workflowsDir) && (strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")) {
		return m.file[workflowsDir], true
	}
	if strings.HasSuffix(base, ".tf") {
		return m.language["HCL"], true
	}
	if strings.HasSuffix(base, ".csproj") {
		return m.language["C#"], true
	}
	for prefix, id := range m.prefix {
		if strings.HasPrefix(base, prefix) {
			return id, true
		}
	}
	return 0, false
}

func skipped(p string) bool {
	for _, dir := range skippedDirs {
		if strings.HasPrefix(p, dir) || strings.Contains(p, "/"+dir) {
			return true
		}
	}
	return false
}

var (
	testStemSuffixes = []string{"_test", ".test", ".spec"}
	testDirs         = []string{"__tests__/", "tests/", "test/"}
)

func isTestFile(p string) bool {
	if !isCodeFile(p) {
		return false
	}
	base := strings.ToLower(path.Base(p))
	stem := strings.TrimSuffix(base, path.Ext(base))
	for _, suffix := range testStemSuffixes {
		if strings.HasSuffix(stem, suffix) {
			return true
		}
	}
	if strings.HasPrefix(stem, "test_") || strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "test.kt") {
		return true
	}
	for _, dir := range testDirs {
		if strings.HasPrefix(p, dir) || strings.Contains(p, "/"+dir) {
			return true
		}
	}
	return false
}

func isCodeFile(p string) bool {
	return codeExtensions[strings.ToLower(path.Ext(p))]
}

func requirementNames(text string) []string {
	var names []string
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		if i := strings.IndexAny(line, "=<>!~[;@ "); i >= 0 {
			line = line[:i]
		}
		names = append(names, strings.ReplaceAll(strings.ToLower(line), "_", "-"))
	}
	return names
}
