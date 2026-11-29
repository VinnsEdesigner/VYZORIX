"""Tests for the comment-strip guard.

The guard exists because the scanner cannot tell JSX text from code: `<code>/*</code>`
reads as an unterminated block comment and swallows the rest of the file. That silently
destroyed a real file once, so the properties below are load-bearing:

  - a real truncation is refused;
  - a legitimate strip (comment lines, trailing comments, JSX comments) is accepted.

Run: python3 scripts/strip_comments_test.py
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))

from strip_comments import safe_to_write, strip_comments, tidy  # noqa: E402

CASES = [
    # (name, source, should_be_accepted)
    (
        "jsx text with /* must be refused",
        "const A = () => <p>Use <code>/*</code> open</p>;\nexport function tail() { return 2; }\n",
        False,
    ),
    (
        "unterminated block swallowing the tail must be refused",
        "function a() {}\nfunction b() {}\n/* unterminated\nfunction c() {}\n",
        False,
    ),
    ("an inline // comment is accepted", "var x = 1; // set x\nfunction f() { return x; }\n", True),
    ("an inline /* */ comment is accepted", "try { a(); } catch { /* dead */ }\n", True),
    (
        "a single-line JSX comment is accepted",
        "const A = () => (<div>\n  {/* note */}\n  <p>x</p>\n</div>);\n",
        True,
    ),
    (
        "a multi-line JSX comment is accepted",
        "const A = () => (<div>\n  {/* one\n      two */}\n  <p>x</p>\n</div>);\n",
        True,
    ),
    (
        "a mostly-comment file is accepted",
        "// a\n// b\n// c\nfunction f() { return 1; }\nmodule.exports = { f };\n",
        True,
    ),
    ("a regex containing // is accepted", "const re = /a\\/\\/b/;\nfunction f() { return re; }\n", True),
    ("a string containing // is accepted", 'const u = "https://x.dev/a";\nfunction f() { return u; }\n', True),
    ("a jsdoc block is accepted", "/**\n * Doc\n * More\n */\nfunction f() { return 1; }\n", True),
]


def main() -> int:
    failures = 0
    for name, source, should_accept in CASES:
        reason = safe_to_write(source, tidy(strip_comments(source)))
        accepted = reason is None
        if accepted != should_accept:
            failures += 1
            print(f"FAIL {name}: accepted={accepted}, want {should_accept} ({reason})")
        else:
            print(f"PASS {name}")

    print(f"\n{len(CASES) - failures}/{len(CASES)} passed")

    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
