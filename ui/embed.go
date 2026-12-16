// Package ui bundles the dashboard in the Hooklens binary.
package ui

import "embed"

//go:embed index.html style.css app.js signing.js favicon.svg
var Assets embed.FS
