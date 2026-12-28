"use client";

import "./globals.css";

// Replaces the page when even the frame around it fails. The one built into
// Next.js uses inline styles, which the Content-Security-Policy forbids.
export default function GlobalError() {
  return (
    <html lang="en">
      <body>
        <main>
          <h1 className="t-page">The page stopped working</h1>
          <p className="lede mt-3">Load it again. Nothing in your library changed; the work on the NAS carries on.</p>
        </main>
      </body>
    </html>
  );
}
