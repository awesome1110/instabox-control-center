package desktopviewer

import (
	_ "embed"
	"strings"
)

// The viewer page is authored as three readable files under viewer/ and
// assembled once at startup into a single self-contained document, so the
// local server still serves one response and the CSP stays unchanged.

//go:embed viewer/viewer.html
var viewerTemplate string

//go:embed viewer/viewer.css
var viewerCSS string

//go:embed viewer/viewer.js
var viewerJS string

var viewerHTML = strings.NewReplacer(
	"/*{{CSS}}*/", viewerCSS,
	"/*{{JS}}*/", viewerJS,
).Replace(viewerTemplate)
