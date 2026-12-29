"""Render a short FamilyFund summary to mono Ogg Opus without writing audio to disk."""

import io
import json
import sys
from pathlib import Path

import numpy as np
import onnxruntime as ort
import soundfile as sf
from piper_tts import PiperConfig, PiperVoice, SynthesisConfig


def main() -> None:
    text = sys.stdin.buffer.read(1025)
    if not text or len(text) > 1024:
        raise SystemExit(1)

    ort.disable_telemetry_events()
    options = ort.SessionOptions()
    options.intra_op_num_threads = 1
    options.inter_op_num_threads = 1
    options.enable_cpu_mem_arena = False
    config = PiperConfig.from_dict(json.loads(Path("voice.onnx.json").read_bytes()))
    voice = PiperVoice(
        session=ort.InferenceSession(
            "voice.onnx", options, providers=["CPUExecutionProvider"]
        ),
        config=config,
    )
    output = io.BytesIO()
    # Opus accepts 24 kHz, while this voice produces 22.05 kHz.
    with sf.SoundFile(output, "w", 24000, 1, format="OGG", subtype="OPUS") as stream:
        # The English voice pronounces the Nigerian currency as "narrow" without this cue.
        prompt = text.decode().replace(" naira", " nyra")
        speech = voice.synthesize(prompt, SynthesisConfig(sentence_silence=0.15))
        for chunk in speech:
            samples = chunk.audio_float_array
            if not len(samples):
                continue
            positions = np.arange(0, len(samples), chunk.sample_rate / 24000)
            stream.write(np.interp(positions, np.arange(len(samples)), samples))
            if stream.tell() > 24000 * 45:
                raise SystemExit(1)
    sys.stdout.buffer.write(output.getvalue())


if __name__ == "__main__":
    main()
