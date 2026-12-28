---
title: Quick start
icon: mdi:flash
createTime: 2026/10/05 12:00:00
permalink: /getting-started/quick-start/
---

Try sleeve on your own computer before it goes near your real library. You need Docker and one album.

## Start it

```shell
mkdir -p sleeve-try/media sleeve-try/data && cd sleeve-try
docker run --rm --name sleeve --user "$(id -u):$(id -g)" \
  -p 127.0.0.1:8337:8337 \
  -v "$PWD/media:/media" -v "$PWD/data:/data" \
  ghcr.io/spechtlabs/sleeve:latest
```

Open <http://localhost:8337>.

## Drop an album

Drag the folder of a ripped CD onto the page. The bar shows where each file is, and the numbers next to it always add up to what you dropped.

After a minute or two the album is in `media/Music/`, and **History** shows how sleeve recognized it.

## Take it back

Press **Undo** in History. The files move to the attic, and the library is empty again. Your own folder never changed: the browser sent copies.

## Next steps

- [Install it on a NAS](/guides/install/).
- Read [how it decides](/understanding/overview/).
