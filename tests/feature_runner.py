"""go test -exec wrapper for the race and coverage job."""

import os
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from tempfile import TemporaryDirectory


def run_features(binary: str, args: list[str], work: Path) -> None:
    # Keep process-wide application state isolated. Interleave tests from
    # different files so that expensive groups don't all land in one process.
    listing = subprocess.check_output(
        [binary, "-test.list=^(Test|Fuzz|Example)"],
        text=True,
        env={**os.environ, "GOCOVERDIR": str(work)},
    )
    names = listing.splitlines()
    if not names or not all(name.isidentifier() for name in names):
        raise ValueError("Could not list feature tests")
    Path(os.environ["FEATURE_TEST_LIST"]).write_text(listing)
    count = min(3, len(names))

    flags = [
        arg
        for arg in args
        if not arg.startswith(("-test.gocoverdir=", "-test.coverprofile="))
    ]
    profile = next(
        arg.split("=", 1)[1] for arg in args if arg.startswith("-test.coverprofile=")
    )

    def run(i: int) -> subprocess.CompletedProcess[bytes]:
        folder = work / str(i)
        shutil.copytree(os.environ["GOCOVERDIR"], folder)
        tests = "|".join(names[i::count])
        return subprocess.run(
            [
                binary,
                *flags,
                f"-test.run=^({tests})$",
                f"-test.gocoverdir={folder}",
                f"-test.coverprofile={folder}/coverage.out",
            ],
            env={**os.environ, "GOCOVERDIR": str(folder)},
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            check=False,
        )

    # Keep each process's output intact for go test -json. Suppress the partial
    # percentages so go test won't report the first one for the entire suite.
    with ThreadPoolExecutor(count) as pool:
        results = list(pool.map(run, range(count)))
    for result in results:
        for line in result.stdout.splitlines(keepends=True):
            if not line.startswith(b"coverage: "):
                sys.stdout.buffer.write(line)
    if any(result.returncode for result in results):
        sys.exit(1)

    # Just like go test, concatenate atomic records under one header.
    # go tool cover combines the counters of matching source blocks.
    header = b"mode: atomic\n"
    with open(profile, "wb") as combined:
        combined.write(header)
        for i in range(count):
            with (work / str(i) / "coverage.out").open("rb") as source:
                if source.readline() != header or not source.peek(1):
                    raise ValueError("Expected nonempty atomic coverage")
                shutil.copyfileobj(source, combined)


if __name__ == "__main__":
    binary, *args = sys.argv[1:]
    if Path.cwd() != Path(__file__).resolve().parent / "feature":
        os.execv(binary, sys.argv[1:])
    with TemporaryDirectory() as work:
        run_features(binary, args, Path(work))
