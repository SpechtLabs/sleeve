---
title: Troubleshooting
icon: mdi:lifebuoy
order: 30
createTime: 2026/12/28 23:50:00
permalink: /guides/troubleshooting/
---

Start with the log. sleeve says what's wrong and what to try:

```shell
docker compose logs --tail 50 sleeve
```

## Startup problems

| The log says | Do this |
| ------------ | ------- |
| `can't use the folders` | The library and `.sleeve` have to be writable and on one mount. Mount their common parent, not the two folders. For `permission denied`, compare `SLEEVE_UID` with the owner that `ls -ln` shows |
| `can't open the database` | `data` has to belong to `SLEEVE_UID` and lie on a local disk |
| `can't use the origins` | Write the full address with `https://` |
| `sleeve.yaml is a folder` | Docker made it, because the file was missing when the container started. Remove the folder and write the file |
| `has a setting that sleeve doesn't know` | A typo in `sleeve.yaml`, or a line that isn't indented |
| `doesn't belong into` | Keys and passwords go into `.env` |
| Nothing after the AcoustID line | It's reading your library for the first time. Open the page to see [how far it is](existing-library.md) |

## The page doesn't open

- **On the server**, `curl http://127.0.0.1:8337/healthz` has to print `ok`. If it does, the problem is the proxy in front.
- **Tailscale Service:** the console has to show the machine as serving. *Some required ports are missing* means that the service lists another port than the machine offers; see [Open it to yourself only](access.md#under-a-name-of-its-own).
- **"You're signed in as someone sleeve doesn't know"**: the login isn't under `users`. Tagged devices have no login, so sleeve can't let them in.
- **"sleeve doesn't know you"** after a sign-in: the token has none of the groups under `oidc.groups`, and the person isn't under `users`. sleeve's log names who tried.
- **"The sign-in service doesn't answer"**: the container can't reach `oidc.issuer`. The log has the reason.
- **The provider complains about the redirect address**: it has to be the address under `origins` plus `/auth/callback`, letter for letter.
- **The page opens, but every action fails**: `origins` doesn't match the address in your browser, or a proxy changes the host name.

## A drop is paused

*MusicBrainz is overloaded or can't be reached. sleeve tries again by itself.* You don't have to do anything. MusicBrainz sheds load at busy times, and other drops go on in the meantime. The breaks grow from one minute to fifteen while nothing gets through, so sleeve doesn't add to the load. A restart doesn't speed it up.

*AcoustID doesn't accept sleeve's keys.* One of the two keys is missing or wrong. Set [`SLEEVE_ACOUSTID_KEY`](../reference/settings.md#sleeve-acoustid-key) and [`SLEEVE_ACOUSTID_USER_KEY`](../reference/settings.md#sleeve-acoustid-user-key), then run `docker compose up -d`. The drop carries on by itself.

## Everything ends up in the inbox

- Without an AcoustID key, files with poor tags can't be recognised. The log says at the start if the key is missing. After adding it, run `docker compose up -d`; a restart doesn't read `.env`.
- `SLEEVE_ACOUSTID_KEY` has to be an [application key](https://acoustid.org/new-application). The one from your profile belongs in `SLEEVE_ACOUSTID_USER_KEY`.
- Drop an album as one folder. Song by song, there's no album to recognise.

## A match is wrong

Open the entry in **History**, press **Undo this**, and drop the files again. If sleeve decides the same way, [open an issue](https://github.com/SpechtLabs/sleeve/issues/new) with the evidence that History shows. A confident wrong match is the worst mistake sleeve can make.

## An album exists twice

Your old copy has no MusicBrainz ids, so sleeve couldn't know that it's the same album. [Start with an existing library](existing-library.md#what-it-recognises) explains it. Compare the folders, delete the worse one by hand and run a [scan](existing-library.md#after-you-changed-files-by-hand).

## A drop failed

The library is unchanged and the files are safe. Press **Try again**; if it fails the same way, the message names the file. **Move the files to the attic** clears it away.

## Songs are missing in Jellyfin

Look for `Jellyfin` in the log. If there's nothing, `jellyfin.path` is probably not the path that Jellyfin uses. A manual scan in Jellyfin finds the music either way.

## Songs vanish from Navidrome playlists

They got a new title or artist, and Navidrome took them for other songs. [Connect Navidrome](navidrome.md) prevents that from now on.

## The disk fills up

It's most likely the attic; its size is in the menu. [Free the space](undo.md#free-the-space) there.
