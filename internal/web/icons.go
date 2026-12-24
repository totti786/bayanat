package web

import "html/template"

// Outline icons on a 20 unit grid, drawn for this app.
var icons = map[string]string{
	"menu":   `<path d="M3 5.5h14M3 10h14M3 14.5h14"/>`,
	"plus":   `<path d="M10 4v12M4 10h12"/>`,
	"x":      `<path d="M5.5 5.5l9 9M14.5 5.5l-9 9"/>`,
	"up":     `<path d="M10 16V4.5M5.5 9L10 4.5 14.5 9"/>`,
	"check":  `<path d="M4 10.5l4 4 8-9"/>`,
	"warn":   `<path d="M10 3l7.5 13.5h-15zM10 8.5v3.7M10 14.4v.1"/>`,
	"seal":   `<path d="M10 2.2l2.3 2.2h3.3v3.3L17.8 10l-2.2 2.3v3.3h-3.3L10 17.8l-2.3-2.2H4.4v-3.3L2.2 10l2.2-2.3V4.4h3.3z"/><path d="M7.3 10.2l2 2 3.6-4"/>`,
	"search": `<circle cx="9" cy="9" r="5.2"/><path d="M13 13l4 4"/>`,
	"home":   `<path d="M3 9l7-5.5L17 9v7.5h-4.8V12H7.8v4.5H3z"/>`,
	"doc":    `<path d="M5 2.8h7l3.5 3.5v10.9H5zM12 2.8v3.5h3.5M7.5 9.5h5.5M7.5 12h5.5M7.5 14.5h3"/>`,
	"people": `<circle cx="7.3" cy="7" r="2.8"/><path d="M2.2 16.5c.3-3.2 2.3-4.8 5.1-4.8s4.8 1.6 5.1 4.8M12.8 4.6a2.6 2.6 0 010 4.9M14.6 12.1c1.9.6 3 2.1 3.2 4.4"/>`,
	"tag":    `<path d="M3 3.5h6.5l7.3 7.3-6 6L3.5 9.5zM6.6 6.9v.1"/>`,
	"repeat": `<path d="M3.5 9a6 6 0 0110.6-3.2L16.5 8M16.5 4v4h-4M16.5 11a6 6 0 01-10.6 3.2L3.5 12M3.5 16v-4h4"/>`,
	"chart":  `<path d="M3 17h14M5.5 14v-4M10 14V5M14.5 14V8"/>`,
	"layout": `<path d="M3.5 3h13v14h-13zM3.5 7.5h13M8.5 7.5V17"/>`,
	"bell":   `<path d="M4.5 14.5c1-1.2 1.3-2.5 1.3-5a4.2 4.2 0 018.4 0c0 2.5.3 3.8 1.3 5zM8.3 17h3.4"/>`,
	"gear":   `<path d="M3 6h7M14 6h3M3 14h3M10 14h7"/><circle cx="12" cy="6" r="2"/><circle cx="8" cy="14" r="2"/>`,
	"user":   `<circle cx="10" cy="6.7" r="3.2"/><path d="M3.8 17c.4-3.6 2.8-5.3 6.2-5.3s5.8 1.7 6.2 5.3"/>`,
	"globe":  `<circle cx="10" cy="10" r="7"/><path d="M3 10h14M10 3c-4.6 4.6-4.6 9.4 0 14 4.6-4.6 4.6-9.4 0-14z"/>`,
}

func icon(name string) template.HTML {
	return template.HTML(`<svg class="i" viewBox="0 0 20 20" aria-hidden="true">` + icons[name] + `</svg>`)
}
