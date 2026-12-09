package linkedin

import (
	"archive/zip"
	"bytes"
	"fmt"
)

const DemoFileName = "Basic_LinkedInDataExport_demo.zip"

var demoFiles = []struct {
	name string
	text string
}{
	{"Skills.csv", "Name\nTypeScript\nReact.js\nNode.js\nGraphQL\nJest\nPostgreSQL\nAgile\nGo\n"},
	{"Positions.csv", "Company Name,Title,Description,Location,Started On,Finished On\n" +
		"Invented Studio,Senior Frontend Engineer,\"Led the React.js design system and TypeScript migration. Wrote Jest tests for every component.\",Remote,Mar 2021,\n" +
		"Example Labs,Full Stack Developer,\"Built Node.js and Express.js APIs on PostgreSQL, with GraphQL for the mobile app.\",Remote,Jun 2018,Feb 2021\n" +
		"Sample Agency,Web Developer,\"Built JavaScript and CSS sites for small shops.\",Remote,Sep 2016,May 2018\n"},
	{"Profile.csv", "First Name,Last Name,Headline\nAna,Rojas,Invented demo profile\n"},
}

func DemoExport() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range demoFiles {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, fmt.Errorf("build demo export: %w", err)
		}
		if _, err := w.Write([]byte(f.text)); err != nil {
			return nil, fmt.Errorf("build demo export: %w", err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("build demo export: %w", err)
	}
	return buf.Bytes(), nil
}
