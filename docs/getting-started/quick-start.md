---
title: Your first album
icon: mdi:rocket-launch
order: 1
createTime: 2026/10/05 12:00:00
permalink: /getting-started/quick-start/
---

In this tutorial you run sleeve on your own computer, drop an album on it, answer a question and take a decision back. It takes about ten minutes, most of which is the first build. Your real library isn't involved.

You need [Docker](https://docs.docker.com/get-started/get-docker/), git and one album as files: a CD you ripped, or a folder of MP3s.

## Build it

sleeve has no release yet, so you build the image yourself:

```shell
git clone https://github.com/SpechtLabs/sleeve.git && cd sleeve
docker build -f deploy/Dockerfile -t sleeve .
```

## Start it

Make a folder to play in, with one place for music and one for the database:

```shell
mkdir -p ~/sleeve-try/media ~/sleeve-try/data && cd ~/sleeve-try
docker run --rm --name sleeve --user "$(id -u):$(id -g)" \
  -p 127.0.0.1:8337:8337 \
  -v "$PWD/media:/media" -v "$PWD/data:/data" \
  sleeve
```

After a few seconds you see two lines like these:

```text
level=WARN msg="no AcoustID key: files without good tags will wait in the inbox. Get a free key and set $SLEEVE_ACOUSTID_KEY"
level=INFO msg="sleeve is ready" address=0.0.0.0:8337 users=0
```

The warning is fine for now. Open <http://localhost:8337>.

## Drop the album

Drag the album's folder onto the page and let go anywhere.

The drop appears under **Working now**. Below its name is a bar, and under the bar a sum: how many files you dropped, and where each of them is. For a CD of 14 songs, it ends like this:

> **14 files** = 14 shelved

Look into `~/sleeve-try/media/Music`. The songs are in a folder named after the artist and the album, numbered, with a cover inside each file.

If the page says *waiting for you* instead, sleeve wasn't certain about your album. That's no mistake: open **Inbox** and you're already at the step after next.

## See why

Open **History** and click the album. You get the reasons sleeve had, for example:

> - 14 of 14 tracks fit
> - Lengths differ by 0.5 s on average
> - The album title fits

An untouched CD rip often has a stronger one: *The disc layout is exactly the same.* Every entry in History shows its evidence like this.

## Drop something nobody can name

Now make it hard. Copy one song under a meaningless name and strip its tags. The sleeve image has the tool for that; put your own file name into the first line:

```shell
cp "/path/to/any song.mp3" ~/sleeve-try/song.mp3
docker run --rm --user "$(id -u):$(id -g)" -v ~/sleeve-try:/work -w /work \
  --entrypoint ffmpeg sleeve -v error -i song.mp3 -map 0:a -c copy -map_metadata -1 mystery.mp3
```

Drop `mystery.mp3` on the page. A few seconds later the inbox shows a 1, and sleeve asks **Who made this recording?** It could have guessed. It doesn't do that.

Press <kbd>Space</kbd> to hear twenty seconds of the song. Fill in artist and title, then press **File as a single**. The song moves to `Music/<artist>/Singles/`.

## Take it back

Press <kbd>Z</kbd>. The song leaves the library again. The same works for the album: open it in **History** and press **Undo this**.

Look into **Attic**. Everything you took back is there. sleeve empties the attic only when you tell it to.

## Clean up

Press <kbd>Ctrl</kbd>+<kbd>C</kbd> in the terminal and delete `~/sleeve-try`. The album you dropped is still where it was, because the browser only sent copies.

## Where to go next

- Put it next to Jellyfin: [Install on a Synology NAS](../guides/install-synology.md) or [on another server](../guides/install-linux.md).
- See what else you can drop: [Add music](../guides/add-music.md).
- Find out [how sleeve decides](../understanding/how-it-decides.md).
