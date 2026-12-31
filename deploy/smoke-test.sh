#!/usr/bin/env bash
# Starts an image, drops a song on it and waits until sleeve has looked at it.
# usage: deploy/smoke-test.sh IMAGE
set -euo pipefail

image=${1:?usage: smoke-test.sh IMAGE}
name=sleeve-smoke-test
port=${PORT:-18337}
url=http://127.0.0.1:$port
dir=$(mktemp -d)

finish() {
  status=$?
  [ "$status" = 0 ] || docker logs "$name" || true
  docker rm -f "$name" >/dev/null 2>&1 || true
  rm -rf "$dir"
}
trap finish EXIT

mkdir -p "$dir/media" "$dir/data"
# Twenty seconds of noise: nobody knows it, so it has to end up as a question.
docker run --rm --entrypoint ffmpeg "$image" -v error \
  -f lavfi -i "anoisesrc=d=20:c=pink:r=44100:seed=7" -ac 2 -f flac - >"$dir/song.flac"

printf 'workers: 1\nusers: [ines@example.com]\n' >"$dir/sleeve.yaml"
chmod 644 "$dir/sleeve.yaml"
mount="$dir/sleeve.yaml:/etc/sleeve/sleeve.yaml:ro"
grep -q "^users .*ines@example.com .*/etc/sleeve/sleeve.yaml" <<<"$(docker run --rm -v "$mount" "$image" config)" || { echo "it doesn't read its settings file" >&2; exit 1; }

docker run -d --name "$name" --user "$(id -u):$(id -g)" --read-only --tmpfs /tmp --cap-drop ALL \
  -p "127.0.0.1:$port:8337" -v "$dir/media:/media" -v "$dir/data:/data" "$image" serve --listen 0.0.0.0:8337 --offline >/dev/null

for _ in $(seq 30); do
  curl -fsS "$url/healthz" >/dev/null 2>&1 && break
  sleep 1
done
curl -fsS "$url/healthz" >/dev/null
grep -q '<title>sleeve' <<<"$(curl -fsS "$url/")" || { echo "the web page is missing" >&2; exit 1; }

json='Content-Type: application/json'
id=$(curl -fsS -H "$json" -d '{"name":"smoke test","files":[{"path":"song.flac","size":1}]}' "$url/api/drops" | jq -r .id)
curl -fsS -T "$dir/song.flac" "$url/api/drops/$id/file?path=song.flac" >/dev/null
curl -fsS -X POST "$url/api/drops/$id/complete" >/dev/null

for _ in $(seq 60); do
  drop=$(curl -fsS "$url/api/state" | jq -c '.drops[0] | {state, message, count}')
  case $(jq -r .state <<<"$drop") in done | failed) break ;; esac
  sleep 1
done
echo "$drop"
[ "$(jq -r '.count.asked' <<<"$drop")" = 1 ] || { echo "the song isn't in the inbox" >&2; exit 1; }
