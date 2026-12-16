#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
: "${BUILD_MAC:?Set BUILD_MAC in .make.local to the build Mac SSH destination}"
: "${BUILD_HOSTNAME:?Set BUILD_HOSTNAME in .make.local to the expected build Mac hostname}"
case "$BUILD_HOSTNAME" in *[!a-zA-Z0-9._-]*) echo "Invalid hostname" >&2; exit 1;; esac

# Check the SSH identity, daemon and selected BuildKit worker in the same
# remote session as the command. Never invoke the local Docker daemon.
remote() {
  ssh -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=yes -- "$BUILD_MAC" "
    set -eu
    expected='$BUILD_HOSTNAME'
    [ \"\$(hostname)\" = \"\$expected\" ] || { echo 'Unexpected SSH host' >&2; exit 1; }
    docker_local() { docker --context default \"\$@\"; }
    [ \"\$(docker_local context inspect default --format '{{.Endpoints.docker.Host}}')\" = unix:///var/run/docker.sock ] || exit 1
    [ \"\$(docker_local info --format '{{.Name}}')\" = \"\$expected\" ] || exit 1
    docker_local buildx inspect default | grep -F 'org.mobyproject.buildkit.worker.hostname:' | awk '{print \$NF}' | grep -Fx \"\$expected\" >/dev/null || { echo 'Could not verify builder' >&2; exit 1; }
    echo \"Verified Docker builder on \$expected\"
    $1"
}

case "$1" in
  docker-check) remote ':' ;;
  docker-build)
    COPYFILE_DISABLE=1 tar --format=ustar -czf - LICENSE Dockerfile .dockerignore go.mod server/*.go ui/*.go ui/*.html ui/*.css ui/*.js ui/*.svg |
      remote 'docker_local buildx build --builder default --load -t hooklens:latest -'
    ;;
  docker-run)
    remote '
      volumes=$(docker_local volume ls -q)
      volume=hooklens-auth
      if ! echo "$volumes" | grep -qx hooklens-auth && echo "$volumes" | grep -qx hookglow-auth; then
        volume=hookglow-auth
      fi
      docker_local run --pull=never --rm -d --name hooklens -v "$volume:/auth" -p 127.0.0.1:8080:8080 hooklens:latest'
    ;;
  docker-stop) remote 'docker_local stop hooklens' ;;
  docker-logs) remote 'docker_local logs hooklens' ;;
  *) exit 2 ;;
esac
