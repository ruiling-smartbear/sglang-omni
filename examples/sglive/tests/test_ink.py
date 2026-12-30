"""Exercise local Mac annotations without displaying a window or moving the mouse."""

import asyncio
import unittest
from unittest.mock import AsyncMock, Mock, patch

from gateway import config
from gateway.executor.tabs import Tabs
from gateway.session import ink, routing
from gateway.session.gateway import Gateway


class InkTest(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self) -> None:
        self.gateway = Gateway()
        self.addAsyncCleanup(self.gateway.http.aclose)
        self.gateway.broadcast = AsyncMock()
        self.gateway.observer = Mock()
        self.page = Mock()
        self.page.pointer_location.return_value = (321, 210)
        self.gateway.tabs = Tabs([self.page])
        self.enterContext(patch.object(routing, "MACOS", True))
        self.enterContext(
            patch.object(
                routing,
                "settings",
                routing.settings.model_copy(
                    update={
                        "supervised": True,
                        "native_client": True,
                        "multi_cursor": True,
                    }
                ),
            )
        )
        self.route = self.enterContext(
            patch.object(routing, "route_request", new_callable=AsyncMock)
        )
        self.spawn = self.enterContext(patch.object(asyncio, "create_subprocess_exec"))
        self.process = self.spawn.return_value
        self.process.returncode = 0
        self.process.wait.return_value = 0

    async def request(self, words: str, *, voice: bool = True) -> None:
        self.gateway.transcribe = AsyncMock(return_value=words)
        final = asyncio.Event()
        final.set()
        self.gateway.pending = asyncio.create_task(
            self.gateway.handle_utterance(b"voice" if voice else words, None, final)
        )
        await self.gateway.pending

    def test_multi_cursor_is_opt_in_and_native_only(self) -> None:
        self.assertFalse(config.from_command_line([]).multi_cursor)
        with patch.object(config.sys, "platform", "darwin"):
            settings = config.from_command_line(
                ["--supervised", "--native-client", "--desktop", "--multi-cursor"]
            )
        self.assertTrue(settings.multi_cursor)
        with self.assertRaisesRegex(ValueError, "--multi-cursor requires"):
            config.Settings(multi_cursor=True)

    async def test_disabled_keeps_the_existing_route(self) -> None:
        routing.settings = routing.settings.model_copy(update={"multi_cursor": False})
        self.gateway.dictate = AsyncMock(return_value=True)
        await self.request("分出四个光标")
        self.gateway.dictate.assert_awaited_once()
        self.spawn.assert_not_awaited()
        self.page.pointer_location.assert_not_called()

    async def test_native_marks_bypass_planning_and_input(self) -> None:
        for words, voice, arguments in (
            ("请帮我分出四个光标。", True, ["split", "321", "210", "4"]),
            ("分出 12 个鼠标", True, ["split", "321", "210", "12"]),
            ("Split into four cursors!", False, ["split", "321", "210", "4"]),
            ("圈出這裡", True, ["circle", "258", "196", "126", "28"]),
            ("高亮这里", True, ["highlight", "258", "196", "126", "28"]),
            ("光标 -21,40，64 125", False, ["cursors", "-21", "40", "64", "125"]),
        ):
            with self.subTest(words=words):
                await self.request(words, voice=voice)
                self.spawn.assert_awaited_once()
                self.assertEqual(
                    self.spawn.await_args.args, (str(ink.INK_EXECUTABLE), *arguments)
                )
                self.assertEqual(
                    self.gateway.broadcast.await_args.args[0]["status"], "completed"
                )
                self.route.assert_not_awaited()
                self.page.act.assert_not_called()
                self.spawn.reset_mock()

    async def test_dictation_and_muted_speech_cannot_display_marks(self) -> None:
        self.gateway.microphone_held = True
        await self.request("分出四个光标")
        self.spawn.assert_not_awaited()
        self.gateway.microphone_held = False
        self.gateway.dictating = True
        self.gateway.dictate = AsyncMock(return_value=True)
        await self.request("分出四个光标")
        self.gateway.dictate.assert_awaited_once()
        self.spawn.assert_not_awaited()

    async def test_superseding_request_reaps_helper(self) -> None:
        started = asyncio.Event()
        self.process.returncode = None

        async def wait():
            if not started.is_set():
                started.set()
                await asyncio.Future()
            return -9

        self.process.wait.side_effect = wait
        self.process.kill = Mock()
        task = asyncio.create_task(ink.display_ink(ink.Ink("circle"), (20, 20)))
        await asyncio.wait_for(started.wait(), 2)
        task.cancel()
        with self.assertRaises(asyncio.CancelledError):
            await task
        self.process.kill.assert_called_once()
        self.assertEqual(self.process.wait.await_count, 2)

    def test_ambiguous_or_invalid_commands(self) -> None:
        for words in (
            "不要分出四个光标",
            "输入高亮这里",
            "分出四个光标然后点击",
            "分出13个光标",
            "高亮 10 20 -30 40",
            "光标 10 20 30",
            "circle 500000 10 20 30",
            "circle 100 20 40 60; quit",
            "cursors 1 2 " + "3 4 " * 12,
        ):
            self.assertIsNone(ink.ink_action(words), words)
