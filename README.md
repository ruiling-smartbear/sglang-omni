# Music PR GPU evidence — 2026-11-29

These runs used one assigned NVIDIA H200 on Radix. Source commits were frozen before testing; results live on this separate evidence branch so publishing them does not change either tested PR head.

| PR | Tested source commit | Checkpoint revision |
|---|---|---|
| [#4642 MiniMax Music 3](https://github.com/sgl-project/sglang-omni/pull/4642) | `70fb53cf7502135e80cc58bc8516e30dac2f3fc5` | MiniMaxAI/MiniMax-Music3 `1b525ccb685ae809f33027c51c351eeb5833cf72` |
| [#4528 Stable Audio 3](https://github.com/sgl-project/sglang-omni/pull/4528) | `67e64bf983a1f2fc92afbef734a4207fc00edf57` | stabilityai/stable-audio-3-medium `d4d3579395a8ac0df4ab13b5b1d7138ce7290f81` |

Environment: Python 3.12.3, torch 2.14.1+cu130, SGLang 0.5.23, transformers 5.19.0 and NVIDIA driver 595.71.05. Hardware/compiler details are in [hardware.json](hardware.json). The [Music3 freeze](music3/dependency-freeze.txt) and [Stable Audio freeze](stable-audio3/dependency-freeze.txt) each match their benchmark manifest hashes. One dependency environment served both clean checkouts, with PYTHONPATH selecting the tested checkout for each job; the benchmark driver rejects a runtime imported outside that checkout. The freezes differ only in project metadata: pip reports the local Music3 source as sglang-omni==0.2.0 when run inside that checkout, and reports the installed editable Git URL from the Stable Audio checkout. All dependency pins are identical.

## Results and scope

- Music3: 411 unit tests passed with no skips. The real-checkpoint test passed in resident-eager and resident-accelerated modes: 100- and 250-frame requests repeat byte for byte within each mode, with numerical waveform comparison between modes. The test's separate 20-request offload lifecycle loop was not selected; live offload-mode serving was not included. The unit suite includes CUDA memory release, graph replay and stream-synchronization checks.
- Stable Audio 3: 96 unit tests and 2 real-checkpoint HTTP tests passed with no skips. The GPU graph regression covers FA3 and SDPA. The HTTP benchmark contains 156 measured requests per configuration, plus separately recorded warmups; both default and eager configurations passed all sample-count, repeat and batch-parity checks.
- Both source checkouts passed the repository's all-files pre-commit checks. They were sparse checkouts; Rust router files were not materialized. This run does not repeat official-package quality comparisons or cover other GPU architectures.

Music3 also passed all 70 measured benchmark requests: 69 complete audio responses and one intentional cancellation, followed by successful recovery. Twenty repeated/reference groups have identical PCM hashes. Single streams had zero measured playback underrun; four simultaneous mixed-duration streams had a maximum 2.626 s underrun. That load does not maintain uninterrupted real-time playback on this card. See [results-index.json](results-index.json) and the raw summaries for the full scope.

## Measurements

Request latency ends when the HTTP response has been received. Round throughput uses the actual generated audio duration divided by the measured request-round wall time. Hashing, audio parsing, amplitude statistics and sample validation run after all transfers in that round finish. First audio is the arrival of PCM payload bytes, excluding the 44-byte WAV header. Streaming continuity uses transport-chunk arrival times and audio durations; raw chunk observations are retained.

Warmups are in warmup.jsonl and do not enter the measured request summaries. Latency p50 is the median; p95 uses the nearest-rank observation. Throughput is the median of per-round rates. Each plan gives exact requests, seeds, durations, concurrency and repetition counts. These are bounded experiments with one server launch per configuration.

For Stable Audio 3, eager and defaults are the same source and checkpoint with only the compile/graph switches changed. FA3, batching and length grouping remain the same. PCM equality is checked within each configuration: all 36 seeded groups repeat exactly, and the 32 mixed-duration cases match between sequential and concurrency-32 execution. Cross-configuration bit equality is not asserted.

For Music3, full and streaming requests use the same current source. Equality compares decoded PCM within each response format, excluding WAV size fields. The fixed workload also exercises batch 8, four mixed-duration streams, cancellation and a subsequent complete recovery request.

## Reproduce

Clone the repository and detach at the source commit for the selected model. Create a Python 3.12.3 environment and install [environment-requirements.txt](environment-requirements.txt), then install that checkout with `uv pip install --no-deps -e SOURCE_DIR`. This requirements file removes the project entry; all recorded dependency pins remain.

For the native CUDA-wheel environment used here, set CUDA_HOME to the environment's lib/python3.12/site-packages/nvidia/cu13 directory, add CUDA_HOME/bin to PATH and CUDA_HOME/lib to LD_LIBRARY_PATH. The setup also provided lib64 → lib and lib/libcudart.so → libcudart.so.13 symlinks. The bundled imageio_ffmpeg binary was linked as environment/bin/ffmpeg for the encoder fallback tests.

Download the checkpoint at the exact revision above with your authorized Hugging Face account. [checkpoint-files.json](checkpoint-files.json) records every downloaded file's byte size and SHA256; all model LFS hashes were verified before use. Pass the local Hugging Face snapshot directory, whose final path component is the checkpoint revision:

```bash
bash reproduce.sh music3 SOURCE_DIR MODEL_SNAPSHOT OUTPUT_ROOT GPU_UUID
bash reproduce.sh stable-audio3 SOURCE_DIR MODEL_SNAPSHOT OUTPUT_ROOT GPU_UUID
```

[reproduce.sh](reproduce.sh) invokes the benchmark driver and workload shipped at each pinned PR head. It uses one visible GPU and new output directories. The per-task JSON records retain the exact test commands, working directories and environment values; replace the original task root when reproducing tests on another host.

Source, checkpoint and output paths can be absolute or relative to the directory where you invoke the script, including paths containing spaces. Keep OUTPUT_ROOT outside the source checkout so the driver's clean-source check remains valid. The wrapper also supports Bash 3.2; its path handling and both Stable Audio configurations were checked with a command recorder, without rerunning GPU measurements.

## Artifact layout

- Each benchmark directory contains manifest.json, plan.json, warmup.jsonl, requests.jsonl, summary.json and server.log.
- Each test task has a log, JUnit XML and a JSON command/result record. Real-model serving logs and lifecycle metrics are retained beneath the corresponding real-model directory.
- Generated WAV files and checkpoint weight binaries are excluded. Per-request PCM hashes, sample counts, amplitude statistics and chunk measurements remain in the raw JSONL.
- SHA256SUMS covers the published evidence files, excluding itself. The PR descriptions link an immutable evidence commit.
