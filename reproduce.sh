#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 5 ]]; then
  echo "Usage: $0 music3|stable-audio3 SOURCE_DIR MODEL_SNAPSHOT OUTPUT_ROOT GPU_UUID" >&2
  exit 2
fi

model_kind=$1
gpu_uuid=$5

absolute_path() {
  python -c 'import pathlib, sys; print(pathlib.Path(sys.argv[1]).resolve())' "$1"
}

source_directory=$(absolute_path "$2")
model_snapshot=$(absolute_path "$3")
output_root=$(absolute_path "$4")

export CUDA_VISIBLE_DEVICES="$gpu_uuid"
export HF_HUB_OFFLINE=1
export OMP_NUM_THREADS=4
export MKL_NUM_THREADS=4
export TORCHINDUCTOR_COMPILE_THREADS=4
cd "$source_directory"
export PYTHONPATH="$PWD"

case "$model_kind" in
  music3)
    python -m benchmarks.eval.benchmark_music_generation \
      --model-path "$model_snapshot" \
      --model-revision 1b525ccb685ae809f33027c51c351eeb5833cf72 \
      --expected-sha 70fb53cf7502135e80cc58bc8516e30dac2f3fc5 \
      --plan benchmarks/dataset/minimax_music3_http.json \
      --output-dir "$output_root/benchmark" --port 18542 \
      --server-args --model-name MiniMaxAI/MiniMax-Music3 \
      --minimax_music3_ar.engine.max_running_requests 8 \
      --minimax_music3_ar.engine.kv_cache_bytes 4294967296
    ;;
  stable-audio3)
    for mode in default eager; do
      benchmark_command=(
        python -m benchmarks.eval.benchmark_music_generation
        --model-path "$model_snapshot"
        --model-revision d4d3579395a8ac0df4ab13b5b1d7138ce7290f81
        --expected-sha 67e64bf983a1f2fc92afbef734a4207fc00edf57
        --plan benchmarks/dataset/stable_audio3_http.json
        --output-dir "$output_root/benchmark-$mode" --port 18528
        --server-args --model-name stabilityai/stable-audio-3-medium
      )
      if [[ "$mode" == eager ]]; then
        benchmark_command+=(--generation.factory.enable_torch_compile false --generation.factory.enable_cuda_graph false)
      fi
      "${benchmark_command[@]}"
    done
    ;;
  *)
    echo "Unknown model: $model_kind" >&2
    exit 2
    ;;
esac
