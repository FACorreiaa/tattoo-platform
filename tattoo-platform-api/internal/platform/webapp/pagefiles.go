package webapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
)

// pageFilesList is the web build's list of what some pages load, for this server alone: {"/$slug/book":
// ["assets/…js", …]}, by route, with a $ before a part that can be anything. Only a page whose files the browser
// would find late is in it.
const pageFilesList = "page-files.json"

const headEnd = "</head>"

// listedPage is a route with a shell of its own.
type listedPage struct {
	route []string
	shell file
}

// takePageFiles takes the list out of s and makes the shell of each page in it, which names the page's files: they
// then come with the app and not after it. A build without a list has no such page.
func (s site) takePageFiles() ([]listedPage, error) {
	list, ok := s[pageFilesList]
	if !ok {
		return nil, nil
	}
	delete(s, pageFilesList)
	var routes map[string][]string
	if err := json.Unmarshal(list.plain, &routes); err != nil {
		return nil, fmt.Errorf("webapp: read %s: %w", pageFilesList, err)
	}
	shell := s[indexFile].plain
	if bytes.Count(shell, []byte(headEnd)) != 1 {
		return nil, errors.New("webapp: " + indexFile + " has no single " + headEnd + " to name a page's files before")
	}
	pages := make([]listedPage, 0, len(routes))
	for route, names := range routes {
		if len(names) == 0 {
			return nil, fmt.Errorf("webapp: %s names no file for %s", pageFilesList, route)
		}
		var links strings.Builder
		for _, name := range names {
			if _, ok := s[name]; !ok {
				return nil, fmt.Errorf("webapp: %s names %s for %s, which the web build does not have", pageFilesList, name, route)
			}
			// As Vite writes its own. A plain preload would not do: the import then fetches the file again.
			links.WriteString(`  <link rel="modulepreload" crossorigin href="/` + html.EscapeString(name) + "\" />\n  ")
		}
		f, err := newFile(indexFile, bytes.Replace(shell, []byte(headEnd), []byte(links.String()+headEnd), 1))
		if err != nil {
			return nil, err
		}
		pages = append(pages, listedPage{route: parts(route), shell: f})
	}
	return pages, nil
}

func (p listedPage) is(path []string) bool {
	if len(path) != len(p.route) {
		return false
	}
	for i, part := range p.route {
		if path[i] != part && !strings.HasPrefix(part, "$") {
			return false
		}
	}
	return true
}

func parts(path string) []string { return strings.Split(strings.Trim(path, "/"), "/") }

// shellOf is the shell of the page at path.
func (s site) shellOf(path string, listed []listedPage) file {
	at := parts(path)
	for _, p := range listed {
		if p.is(at) {
			return p.shell
		}
	}
	return s[indexFile]
}
