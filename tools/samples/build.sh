#!/usr/bin/env bash
# Builds the code samples marked in the firmware docs (see
# blues-expert/lib/samples.go for the markers).
#
#   tools/samples/build.sh [--prepare] <toolchain>...
#
# Toolchains: arduino, c, python, circuitpython, zephyr. Each builds the
# samples whose names start with it. The samples are extracted from the docs
# first, into build/samples.
#
# What each toolchain needs installed:
#   arduino        arduino-cli, the STMicroelectronics:stm32 core, and the
#                  "Blues Wireless Notecard" and "STM32duino Low Power" libraries
#   c              arm-none-eabi-gcc and git (note-c and the STM32L4 HAL
#                  headers are fetched into build/deps)
#   python,        python3 (pyflakes is installed into build/deps/venv)
#   circuitpython
#   zephyr         west and the Zephyr SDK's arm-zephyr-eabi toolchain. The
#                  workspace is created in build/deps/zephyr (about 1.5 GB),
#                  or set ZEPHYR_WORKSPACE to reuse one.
#
# --prepare, for zephyr, stops once the application and its west.yml are in
# the workspace, so CI can set up west and the SDK from that manifest.
#
# Environment:
#   ARDUINO_FQBNS    boards to build each sketch for (default: Swan and Cygnet)
#   NOTE_C_TAG, ZEPHYR_TAG, NOTE_ZEPHYR_TAG
#                    versions to build against (default: each project's latest
#                    release, which is what the docs tell agents to use)
#   ZEPHYR_BOARD     default swan_r5, the board the sample's overlay is for

set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SAMPLES=$ROOT/build/samples
DEPS=$ROOT/build/deps
SUPPORT=$ROOT/tools/samples

prepare_only=false
toolchains=()
for arg in "$@"; do
  case $arg in
    --prepare) prepare_only=true ;;
    arduino|c|python|circuitpython|zephyr) toolchains+=("$arg") ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done
if [ ${#toolchains[@]} -eq 0 ]; then
  echo "usage: tools/samples/build.sh [--prepare] <arduino|c|python|circuitpython|zephyr>..." >&2
  exit 2
fi

failed=()

# run <label> <command...>: run a build step, and record it if it fails.
run() {
  local label=$1
  shift
  echo "::group::$label"
  if "$@"; then
    echo "::endgroup::"
    echo "PASS  $label"
  else
    echo "::endgroup::"
    echo "FAIL  $label"
    failed+=("$label")
  fi
}

# samples_of <toolchain>: the sample directories of a toolchain. Fails if
# there are none, so a toolchain whose markers were lost doesn't pass quietly.
samples_of() {
  local found=("$SAMPLES/$1"/*/)
  if [ ! -d "${found[0]}" ]; then
    echo "no $1 samples are marked in the docs" >&2
    return 1
  fi
  printf '%s\n' "${found[@]%/}"
}

# latest_release <owner/repo>: the tag of the repository's latest GitHub
# release, found the way the docs tell agents to find it.
latest_release() {
  local tag
  tag=$(curl -sI "https://github.com/$1/releases/latest" | sed -n 's|^[Ll]ocation: .*/tag/||p' | tr -d '\r')
  if [ -z "$tag" ]; then
    echo "could not find the latest release of $1" >&2
    return 1
  fi
  echo "$tag"
}

# fetch <url> <ref> <dir>: a shallow checkout of one tag or branch, reused if
# it is already there.
fetch() {
  local url=$1 ref=$2 dir=$3
  if [ "$(cat "$dir/.fetched-ref" 2>/dev/null)" = "$ref" ]; then
    return 0
  fi
  rm -rf "$dir"
  git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$ref" "$url" "$dir" || return 1
  echo "$ref" > "$dir/.fetched-ref"
}

build_arduino() {
  local sketches sketch fqbn
  sketches=$(samples_of arduino) || return 1
  for fqbn in ${ARDUINO_FQBNS:-STMicroelectronics:stm32:Blues:pnum=SWAN_R5 STMicroelectronics:stm32:Blues:pnum=CYGNET}; do
    for sketch in $sketches; do
      run "arduino/$(basename "$sketch") for ${fqbn##*=}" \
        arduino-cli compile --fqbn "$fqbn" --warnings default "$sketch"
    done
  done
}

build_c() {
  local samples sample note_c_tag
  samples=$(samples_of c) || return 1
  note_c_tag=${NOTE_C_TAG:-$(latest_release blues/note-c)} || return 1
  echo "Building against note-c $note_c_tag"
  fetch https://github.com/blues/note-c "$note_c_tag" "$DEPS/note-c" || return 1
  # The STM32L4 HAL, for the types and calls in the sample's hooks. Pinned:
  # the sample's use of note-c is what this checks, not the HAL's releases.
  fetch https://github.com/STMicroelectronics/stm32l4xx_hal_driver v1.13.6 "$DEPS/stm32l4xx_hal_driver" || return 1
  fetch https://github.com/STMicroelectronics/cmsis_device_l4 v1.7.5 "$DEPS/cmsis_device_l4" || return 1
  fetch https://github.com/STMicroelectronics/cmsis_core v5.9.0 "$DEPS/cmsis_core" || return 1

  for sample in $samples; do
    # Compiles each source file without linking: the sample is the Notecard
    # part of a CubeMX project, not a whole program.
    run "c/$(basename "$sample")" \
      arm-none-eabi-gcc -mcpu=cortex-m4 -mthumb -std=gnu11 -Wall -Werror -fsyntax-only \
        -DSTM32L433xx -DUSE_HAL_DRIVER \
        -I "$sample" -I "$SUPPORT/stm32" -I "$DEPS/note-c" \
        -I "$DEPS/stm32l4xx_hal_driver/Inc" \
        -I "$DEPS/cmsis_device_l4/Include" \
        -I "$DEPS/cmsis_core/Include" \
        "$sample"/*.c
  done
}

# Checks syntax, and with pyflakes, undefined names and unused imports. It
# doesn't import the samples: their libraries need the hardware.
build_python() {
  local toolchain=$1 samples sample
  samples=$(samples_of "$toolchain") || return 1
  if [ ! -x "$DEPS/venv/bin/pyflakes" ]; then
    python3 -m venv "$DEPS/venv" || return 1
    "$DEPS/venv/bin/pip" install --quiet pyflakes || return 1
  fi
  for sample in $samples; do
    run "$toolchain/$(basename "$sample")" \
      sh -c '"$1/bin/python" -m compileall -q "$2" && "$1/bin/pyflakes" "$2"' sh "$DEPS/venv" "$sample"
  done
}

build_zephyr() {
  local samples sample name workspace zephyr_tag note_zephyr_tag board
  samples=$(samples_of zephyr) || return 1
  workspace=${ZEPHYR_WORKSPACE:-$DEPS/zephyr}
  board=${ZEPHYR_BOARD:-swan_r5}
  mkdir -p "$workspace"

  for sample in $samples; do
    name=$(basename "$sample")
    # The sample that carries west.yml is the workspace's manifest
    # repository, at app/; any other builds in the same workspace.
    if [ -f "$sample/west.yml" ]; then
      zephyr_tag=${ZEPHYR_TAG:-$(latest_release zephyrproject-rtos/zephyr)} || return 1
      note_zephyr_tag=${NOTE_ZEPHYR_TAG:-$(latest_release blues/note-zephyr)} || return 1
      echo "Building against Zephyr $zephyr_tag and note-zephyr $note_zephyr_tag"
      rm -rf "$workspace/app"
      cp -R "$sample" "$workspace/app"
      # The docs' west.yml leaves the two versions for the agent to fill in.
      if ! grep -q '<latest Zephyr tag>' "$workspace/app/west.yml" ||
         ! grep -q '<latest note-zephyr tag>' "$workspace/app/west.yml"; then
        echo "west.yml no longer has the <latest Zephyr tag> and <latest note-zephyr tag> placeholders; update tools/samples/build.sh" >&2
        return 1
      fi
      sed -i.bak -e "s|<latest Zephyr tag>|$zephyr_tag|" -e "s|<latest note-zephyr tag>|$note_zephyr_tag|" "$workspace/app/west.yml"
      rm "$workspace/app/west.yml.bak"
    else
      rm -rf "$workspace/$name"
      cp -R "$sample" "$workspace/$name"
    fi
  done
  if [ ! -f "$workspace/app/west.yml" ]; then
    echo "no zephyr sample has a west.yml to create the workspace from" >&2
    return 1
  fi
  if $prepare_only; then
    echo "Prepared $workspace/app"
    return 0
  fi

  if [ ! -d "$workspace/.west" ]; then
    (cd "$workspace" && west init -l app) || return 1
  fi
  (cd "$workspace" && west update --narrow --fetch-opt=--depth=1) || return 1

  for sample in $samples; do
    name=$(basename "$sample")
    [ -f "$sample/west.yml" ] && name=app
    run "zephyr/$(basename "$sample") for $board" \
      sh -c 'cd "$1" && west build -p always -b "$2" "$3" -d "build-$3"' sh "$workspace" "$board" "$name"
  done
}

echo "Extracting the samples from the docs"
(cd "$ROOT" && go run ./blues-expert/cmd/extract-samples "$SAMPLES")
mkdir -p "$DEPS"

for toolchain in "${toolchains[@]}"; do
  case $toolchain in
    arduino) build_arduino || failed+=("arduino") ;;
    c) build_c || failed+=("c") ;;
    python|circuitpython) build_python "$toolchain" || failed+=("$toolchain") ;;
    zephyr) build_zephyr || failed+=("zephyr") ;;
  esac
done

if [ ${#failed[@]} -gt 0 ]; then
  echo
  echo "Failed:"
  printf '  %s\n' "${failed[@]}"
  exit 1
fi
echo
if $prepare_only; then
  echo "Prepared; nothing was built."
else
  echo "All samples built."
fi
