---
pageLayout: home
title: sleeve
externalLinkIcon: false
config:
  - type: doc-hero
    hero:
      name: sleeve
      text: Drop music in, find it in your library
      tagline: >-
        sleeve runs next to Jellyfin on your NAS. It works out what you dropped, tags it and files it.
        When it isn't certain, it asks.
      image: /images/sleeve.svg
      actions:
        - text: Your first album
          link: /getting-started/quick-start/
          theme: brand
          icon: mdi:rocket-launch
        - text: Install on a NAS
          link: /guides/install-synology/
          theme: alt
          icon: mdi:nas
        - text: How it decides
          link: /understanding/how-it-decides/
          theme: alt
          icon: mdi:scale-balance
  - type: features
    title: What you can rely on
    features:
      - title: Proof, not guesses
        icon: mdi:fingerprint
        details: Disc layout, sound, or names and lengths that agree. Every album in History shows which.
        link: /understanding/how-it-decides/
      - title: The audio stays the same
        icon: mdi:waveform
        details: sleeve compares every decoded sample before and after tagging. One difference, and the file stays out.
        link: /understanding/safety/
      - title: The better copy wins
        icon: mdi:trophy
        details: Drop the FLAC, and it takes the place of the MP3. The old copy waits in the attic.
        link: /understanding/quality/
      - title: Piles are fine
        icon: mdi:file-tree
        details: Thousands of recovered files without folders or names become albums again.
        link: /guides/add-music/#a-pile-of-recovered-files
      - title: Everything can be undone
        icon: mdi:undo
        details: Imports, replacements and your own answers. Nothing is deleted unless you empty the attic.
        link: /guides/undo/
      - title: Your music stays home
        icon: mdi:home-lock
        details: Three free services learn fingerprints and names, never your files. There's no telemetry.
        link: /understanding/privacy/
  - type: custom
---

## A question takes five seconds

Most albums go through without you. For the others, sleeve shows what it knows and marks only the differences.

![The inbox compares three editions of an album with your files](./.vuepress/public/images/inbox-light.png#gh-light-mode-only)

![The inbox compares three editions of an album with your files](./.vuepress/public/images/inbox-dark.png#gh-dark-mode-only)

## Find your way

| You want to | Read |
| ----------- | ---- |
| Try it on your computer | [Your first album](getting-started/quick-start.md) |
| Run it for real | [On a Synology NAS](guides/install-synology.md) or [another server](guides/install-linux.md), then [open it to yourself only](guides/access.md) and [connect Jellyfin](guides/jellyfin.md) |
| Bring the music you have | [Start with an existing library](guides/existing-library.md) |
| Know what you can drop | [Add music](guides/add-music.md) |
| Fix something | [Troubleshooting](guides/troubleshooting.md) |
| Look something up | [Settings](reference/settings.md), [files and tags](reference/files.md), [questions and keys](reference/questions.md) |
