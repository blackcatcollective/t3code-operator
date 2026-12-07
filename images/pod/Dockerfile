# Only in this fork: the image for our own T3 pod. The pod cannot become root, so
# every Debian package that its agents and projects need is here.
ARG ENVIRONMENT=ghcr.io/blackcatcollective/t3code-operator/environment:latest
FROM ${ENVIRONMENT}

USER root
# The upgrade keeps the amd64 libraries at the same version as their i386 ones.
RUN dpkg --add-architecture i386 \
  && apt-get update \
  && apt-get upgrade -y \
  && apt-get install -y --no-install-recommends \
    # Agents and the fleet agent config
    ansible ansible-lint fd-find gawk python3-venv ripgrep rsync tmux \
    # wheelhouse
    cmake dbus ffmpeg libayatana-appindicator3-dev librsvg2-dev libssl-dev libwebkit2gtk-4.1-dev libxdo-dev lld \
    pkg-config rustup xauth xdotool xvfb \
    # armada-native: tools/devenv/Dockerfile there
    clang-19 fonts-wine g++ imagemagick libgl1:i386 libgl1-mesa-dri libgl1-mesa-dri:i386 libxcursor1:i386 \
    libxrandr2:i386 lld-19 llvm-19 mesa-utils mingw-w64-i686-dev ninja-build python3-pefile python3-unicorn wine \
    wine32:i386 \
  && rm -rf /var/lib/apt/lists/* \
  && ln -s /usr/lib/llvm-19/bin/clang /usr/local/bin/clang-cl \
  && ln -s /home/node/armada /armada \
  && install -d -m 1777 /tmp/.X11-unix
USER node
