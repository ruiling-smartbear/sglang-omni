"""Short-lived, click-through marks for the native Mac bar."""

from __future__ import annotations

import asyncio
import math
import re
from dataclasses import dataclass
from pathlib import Path
from typing import Literal

from gateway.child_process import child_options
from gateway.session.phrases import in_simplified

INK_EXECUTABLE = Path(__file__).resolve().parents[1] / "sglive-native-ink"
MAX_COORDINATE_POINTS = 100_000
MARK_WIDTH_POINTS = 126
MARK_HEIGHT_POINTS = 28
MARK_NAMES = {
    "circle": "circle",
    "圈出": "circle",
    "highlight": "highlight",
    "高亮": "highlight",
    "cursors": "cursors",
    "光标": "cursors",
}


@dataclass(frozen=True)
class Ink:
    name: Literal["circle", "highlight", "cursors"]
    coordinates: tuple[int, ...] = ()
    count: int = 0

    def arguments(self, pointer: tuple[float, float] | None) -> list[str]:
        if self.coordinates:
            return [self.name, *map(str, self.coordinates)]
        if pointer is None:
            raise ValueError("No pointer location")
        x, y = pointer
        if self.name == "cursors":
            return ["split", str(math.floor(x)), str(math.floor(y)), str(self.count)]
        return [
            self.name,
            str(round(x - MARK_WIDTH_POINTS / 2)),
            str(round(y - MARK_HEIGHT_POINTS / 2)),
            str(MARK_WIDTH_POINTS),
            str(MARK_HEIGHT_POINTS),
        ]


def ink_action(text: str) -> Ink | None:
    phrase = in_simplified(text).translate(str.maketrans("標這裡幫", "标这里帮"))
    phrase = phrase.strip().lower().rstrip("。.!！ ")
    phrase = re.sub(r"^(?:请你?|麻烦你?|please )?(?:帮我|给我)?", "", phrase)
    phrase = phrase.removesuffix("吧").strip()
    if phrase in ("圈出这里", "圈一下这里", "把这里圈起来", "circle here"):
        return Ink("circle")
    if phrase in ("高亮这里", "高亮一下这里", "highlight here"):
        return Ink("highlight")
    split = re.fullmatch(
        r"分出\s*([二两三四五六七八九十]|[2-9]|1[0-2])\s*个(?:鼠标|光标)|split into ([2-9]|1[0-2]|four) cursors",
        phrase,
    )
    if split:
        number = split[1] or split[2]
        if number == "four":
            number = "4"
        return Ink(
            "cursors",
            count=(
                int(number)
                if number.isdigit()
                else "零一二三四五六七八九十".index(number.replace("两", "二"))
            ),
        )
    label, _, coordinates = phrase.partition(" ")
    if label not in MARK_NAMES or not re.fullmatch(
        r"-?[0-9]{1,6}(?:[ ,，]+-?[0-9]{1,6}){1,23}", coordinates
    ):
        return None
    values = tuple(map(int, re.split(r"[ ,，]+", coordinates)))
    if max(map(abs, values)) > MAX_COORDINATE_POINTS:
        return None
    if MARK_NAMES[label] == "cursors":
        return Ink("cursors", values) if len(values) % 2 == 0 else None
    if len(values) != 4 or min(values[2:]) < 1:
        return None
    return Ink("circle" if MARK_NAMES[label] == "circle" else "highlight", values)


async def display_ink(mark: Ink, pointer: tuple[float, float] | None) -> None:
    process = await asyncio.create_subprocess_exec(
        str(INK_EXECUTABLE),
        *mark.arguments(pointer),
        stdin=asyncio.subprocess.DEVNULL,
        stdout=asyncio.subprocess.DEVNULL,
        stderr=asyncio.subprocess.DEVNULL,
        **child_options(),
    )
    try:
        if await asyncio.wait_for(process.wait(), 6) != 0:
            raise RuntimeError("SGLive could not display the mark")
    finally:
        if process.returncode is None:
            try:
                process.kill()
            except ProcessLookupError:
                pass
            await process.wait()
