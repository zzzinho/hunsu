# hunsu serve 이미지. 인자는 차트(deploy/hunsu)가 넘긴다.

# Go 가 교차 컴파일하므로 빌드 단계는 빌더의 플랫폼에서 돈다. 에뮬레이션이 필요 없다.
# trixie 변형을 쓰는 이유: 버전을 찍는 데 git 이 필요한데 alpine 변형에는 없다.
FROM --platform=$BUILDPLATFORM public.ecr.aws/docker/library/golang:1.27-trixie AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
# 컨텍스트 파일의 소유자가 root 가 아니어도 git 이 읽게 한다.
# 컨텍스트를 붙이기 전에 둔다. 깨진 .git 파일이 있는 폴더에서는 git config 도 실패한다.
RUN git config --global --add safe.directory /src
# 컨텍스트에 .git 이 있으면 Go 가 git 태그·커밋으로 버전(hunsu -version)을 넣는다. .git 은 이 단계에만 있다.
# worktree 의 .git 은 컨테이너 밖 경로를 가리키는 파일이라 git 이 읽지 못한다. 그때는 버전 없이 빌드한다.
RUN --mount=type=bind,target=. \
    --mount=type=cache,target=/root/.cache/go-build <<"EOF"
set -eu
buildvcs=auto
if ! git rev-parse --git-dir >/dev/null 2>&1; then
  echo "hunsu: no readable .git in the build context, building without version info" >&2
  buildvcs=false
fi
CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
  go build -buildvcs="$buildvcs" -trimpath -ldflags="-s -w" -o /out/hunsu .
EOF

# 바이너리 하나만 둔다. 화면 파일은 바이너리에 들어 있고 셸·CA 인증서·사용자 목록은 쓰지 않는다.
FROM scratch
COPY --from=build /out/hunsu /hunsu
# 차트의 runAsUser 와 같다. 차트 밖에서 띄워도 root 로 돌지 않는다.
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/hunsu"]
