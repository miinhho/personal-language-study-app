from hashlib import sha256
from io import BytesIO
from unittest.mock import Mock
from urllib.error import HTTPError, URLError

import pytest

from study_pipeline import sources

URL = "https://example.org/dict"
FILES = {"dict": (URL, sha256(b"valid").hexdigest())}


@pytest.fixture
def upstream(monkeypatch, tmp_path):
    fetch, sleep = Mock(), Mock()
    monkeypatch.setattr(sources, "DATA", tmp_path)
    monkeypatch.setattr(sources, "urlopen", fetch)
    monkeypatch.setattr(sources, "sleep", sleep)
    return fetch, sleep


def test_recovery_restarts_partial_download_and_verifies_cache(upstream, tmp_path):
    fetch, sleep = upstream

    class Interrupted(BytesIO):
        def read(self, size):
            if self.tell():
                raise ConnectionResetError()
            return super().read(size)

    busy = HTTPError(URL, 503, "Backend.max_conn reached", {}, BytesIO())
    fetch.side_effect = [busy, Interrupted(b"partial data"), BytesIO(b"valid")]
    sources.prepare(FILES)
    sources.prepare(FILES)
    assert busy.closed
    assert (tmp_path / "dict").read_bytes() == b"valid"
    assert fetch.call_count == 3
    assert sleep.call_count == 2


@pytest.mark.parametrize("error", [HTTPError(URL, 503, "busy", {}, None), URLError(TimeoutError())])
def test_transient_failure_has_bounded_backoff(upstream, tmp_path, error):
    fetch, sleep = upstream
    fetch.side_effect = error
    with pytest.raises(type(error)):
        sources.prepare(FILES)
    assert fetch.call_count == 5
    assert sleep.call_count == 4
    for attempt, call in enumerate(sleep.call_args_list):
        assert 2**attempt <= call.args[0] <= 2 ** (attempt + 1)
    assert not list(tmp_path.iterdir())


def test_permanent_http_error_is_not_retried(upstream):
    fetch, sleep = upstream
    fetch.side_effect = HTTPError(URL, 404, "missing", {}, None)
    with pytest.raises(HTTPError):
        sources.prepare(FILES)
    fetch.assert_called_once()
    sleep.assert_not_called()


def test_untrusted_download_is_not_published_or_retried(upstream, tmp_path):
    fetch, sleep = upstream
    fetch.return_value = BytesIO(b"damaged")
    with pytest.raises(ValueError, match="SHA256"):
        sources.prepare(FILES)
    fetch.assert_called_once()
    sleep.assert_not_called()
    assert not list(tmp_path.iterdir())


def test_unverified_local_input_is_preserved(upstream, tmp_path):
    fetch, _ = upstream
    path = tmp_path / "dict"
    path.write_bytes(b"old")
    with pytest.raises(ValueError, match="SHA256"):
        sources.prepare(FILES)
    assert path.read_bytes() == b"old"
    fetch.assert_not_called()
