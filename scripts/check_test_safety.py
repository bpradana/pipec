"""Reject destructive command literals and explicit filesystem deletion in test code."""
from pathlib import Path
import re

forbidden = re.compile(
    r"(?<![\w.-])(?:rm|rmdir|unlink|shred|truncate|wipefs|mkfs|rmtree|remove_file|remove_dir_all|RemoveAll|Remove)\b"
    r"|\bfind\b[^\n]*\s-delete\b|\b(?:os|Path|shutil)\.remove\b"
)
paths = list(Path(".").glob("**/*_test.go"))
for folder in ("bench", "scripts", ".github/workflows"):
    paths.extend(Path(folder).rglob("*"))
paths.append(Path("mise.toml"))
for path in paths:
    if path == Path("scripts/check_test_safety.py") or path.suffix not in {
        ".py", ".sh", ".go", ".toml", ".yml", ".yaml"
    }:
        continue
    for number, line in enumerate(path.read_text().splitlines(), 1):
        if forbidden.search(line):
            raise SystemExit(f"{path}:{number}: forbidden destructive operation")
