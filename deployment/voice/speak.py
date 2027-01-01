"""Render an authorized summary locally as mono Ogg Opus. Never persist the speech."""

import io
import re
import string
import sys

import numpy as np
import onnxruntime as ort
import soundfile as sf
from piper_tts.phonemize_espeak import EspeakPhonemizer

RATE = 24000

# KittenTTS 0.8's English phoneme vocabulary. Positions are part of the ONNX input format.
SYMBOLS = (
    '$;:,.!?¡¿—…"«»"" '
    + string.ascii_uppercase
    + string.ascii_lowercase
    + "ɑɐɒæɓʙβɔɕçɗɖðʤəɘɚɛɜɝɞɟʄɡɠɢʛɦɧħɥʜɨɪʝɭɬɫɮʟɱɯɰŋɳɲɴøɵɸθœɶʘ"
    + "ɹɺɾɻʀʁɽʂʃʈʧʉʊʋⱱʌɣɤʍχʎʏʑʐʒʔʡʕʢǀǁǂǃˈˌːˑʼʴʰʱʲʷˠˤ˞↓↑→↗↘'̩'ᵻ"
)
VOCAB = {char: index for index, char in enumerate(SYMBOLS)}


def spoken_number(match: re.Match) -> str:
    # Keep scale words distinct, e.g. "12,250" -> "12 thousand, 2 hundred and 50".
    # Without the pause the model can swallow "thousand" before the next digit.
    groups = match[0].split(",")
    scales = (
        "",
        "thousand",
        "million",
        "billion",
        "trillion",
        "quadrillion",
        "quintillion",
    )
    parts = []
    for index, group in enumerate(groups):
        hundreds, units = divmod(int(group), 100)
        if not (hundreds or units):
            continue
        words = f"{hundreds} hundred" if hundreds else ""
        if units:
            words += (" and " if hundreds else "") + str(units)
        scale = scales[len(groups) - index - 1]
        parts.append(f"{words} {scale}".strip())
    return ", ".join(parts) or "zero"


def phrases(text: str):
    # Cue the pronunciation of the Nigerian currency without changing the written reply.
    text = text.replace(" naira", " nyra").replace("’", "'")
    text = re.sub(r"\b\d{1,3}(?:,\d{3})+\b", spoken_number, text)
    # Dates in the summary have no grouping separator. Read 2027 as "twenty twenty seven".
    text = re.sub(r"\b(19|20)([1-9]\d)\b", r"\1 \2", text)
    engine = EspeakPhonemizer()
    for sentence in re.split(r"(?<=[.!?])\s+", text):
        for sounds in engine.phonemize("en-us", sentence):
            tokens = " ".join(re.findall(r"\w+|[^\w\s]", "".join(sounds)))
            ids = [VOCAB[c] for c in tokens if c in VOCAB]
            if not ids or len(ids) > 180:
                raise SystemExit(1)
            yield sentence, [0, *ids, 10, 0]


def main() -> None:
    text = sys.stdin.buffer.read(1025)
    if not text or len(text) > 1024:
        raise SystemExit(1)

    ort.disable_telemetry_events()
    options = ort.SessionOptions()
    options.intra_op_num_threads = 1
    options.inter_op_num_threads = 1
    options.enable_cpu_mem_arena = False
    options.enable_mem_pattern = False
    voice = ort.InferenceSession(
        "voice.onnx", options, providers=["CPUExecutionProvider"]
    )
    with np.load("voices.npz", allow_pickle=False) as voices:
        styles = voices["expr-voice-4-f"]  # Rosie
    output = io.BytesIO()
    with sf.SoundFile(output, "w", RATE, 1, format="OGG", subtype="OPUS") as stream:
        for sentence, ids in phrases(text.decode()):
            samples = voice.run(
                None,
                {
                    "input_ids": np.array([ids], np.int64),
                    "style": styles[[min(len(sentence), len(styles) - 1)]],
                    "speed": np.array([1.14], np.float32),
                },
            )[0].reshape(-1)
            speech = np.flatnonzero(np.abs(samples) > 0.005)
            if speech.size == 0:
                raise SystemExit(1)
            margin = int(RATE * 0.08)
            stream.write(samples[max(0, speech[0] - margin) : speech[-1] + margin])
            stream.write(np.zeros(round(0.16 * RATE), dtype=np.float32))
            if stream.tell() > RATE * 45:
                raise SystemExit(1)
    sys.stdout.buffer.write(output.getvalue())


if __name__ == "__main__":
    main()
