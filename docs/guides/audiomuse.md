---
title: Connect AudioMuse-AI
icon: mdi:waveform
order: 4
createTime: 2027/01/01 02:00:00
permalink: /guides/audiomuse/
---

[AudioMuse-AI](https://github.com/NeptuneHub/AudioMuse-AI) listens to your songs and finds others that sound alike. It doesn't notice new music by itself. Connect the two, and sleeve asks it to listen whenever you've added something.

You need an AudioMuse-AI that already works with your music server, and the API token from its setup.

## Connect it

1. Add the address to `sleeve.yaml`, as sleeve's container reaches it:

   ```yaml
   audiomuse:
     url: http://audiomuse:8000
   ```

   The name `audiomuse` works if both containers share a Docker network.

2. Add the token to sleeve's `.env`:

   ```shell
   SLEEVE_AUDIOMUSE_TOKEN=the-token
   ```

3. Run `docker compose up -d`.

## When it listens

sleeve waits until nothing has changed for 15 minutes, then asks for one analysis. That covers a whole evening of drops, and your music server gets time to find the songs first: AudioMuse only knows what the server has.

Every analysis goes through the whole library and skips the songs it knows, so only the first one takes long. It needs hours for a few thousand songs on a small NAS. If AudioMuse is busy or doesn't answer, sleeve asks again every 15 minutes.

sleeve also asks 15 minutes after each of its own starts, in case a restart got in between. Audiobooks don't count as new music.

## Check it worked

Wait 15 minutes after the start, then look at `docker compose logs sleeve`:

| The log says | Meaning |
| ------------ | ------- |
| `AudioMuse listens to the new music` | The analysis has started. AudioMuse's own page shows how far it is |
| `AudioMuse is busy, so the new music waits` | Another analysis is running. sleeve asks again |
| `AudioMuse refused the token` | `SLEEVE_AUDIOMUSE_TOKEN` isn't the token from AudioMuse's setup |
| `AudioMuse has an address but no token` | `SLEEVE_AUDIOMUSE_TOKEN` is missing |
