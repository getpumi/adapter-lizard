# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: The Pumi Authors

# The adapter runs this program with python3 -I in the workspace. It reads a
# JSON list of file paths from standard input, keeps the ones that lizard has
# a reader for, measures them with lizard and writes one JSON object: lizard's
# version and, for each file it measured, its functions with their first line,
# cyclomatic complexity and number of parameters.
import json
import sys

# -I keeps the user's site packages and PYTHON variables out. Before Python
# 3.11 it still puts the current directory first on the path, so a module of
# the workspace, such as a lizard.py, could replace lizard's own; drop it.
sys.path = [p for p in sys.path if p not in ("", ".")]
# lizard 1.26.1 puts the directory of sys.argv[0] first on the path when it is
# imported, and with -c that is "-c", whose directory is the workspace.
sys.argv = [""]

import lizard  # noqa: E402
from lizard_languages import get_reader_for  # noqa: E402

paths = [p for p in json.load(sys.stdin) if get_reader_for(p)]
files = []
for info in lizard.analyze_files(paths):
    files.append({
        "path": info.filename,
        "functions": [
            {
                "name": f.name,
                "line": f.start_line,
                "complexity": f.cyclomatic_complexity,
                "parameters": f.parameter_count,
            }
            for f in info.function_list
        ],
    })
json.dump({"version": lizard.version, "files": files}, sys.stdout)
