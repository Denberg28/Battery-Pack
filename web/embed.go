package web

import "embed"

/* Assets — Embedded offline frontend bundle
   Embeds all HTML, CSS, and JS files directly into the compiled executable so
   BatteryPackGuide.exe runs 100% offline with zero external files or CDNs. */

//go:embed index.html styles.css app.js diagram.js
var Assets embed.FS
