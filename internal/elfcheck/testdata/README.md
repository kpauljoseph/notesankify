# Test executables

Both files are `getenv.c` compiled for x86-64 Linux and stripped:

    gcc -c -O1 -fno-pic -fno-pie -o getenv.o getenv.c
    zig cc -target x86_64-linux-gnu -no-pie -o out getenv.o
    strip out

- `zig013-aliased`: linked by zig 0.13.0. Every glibc data object (stderr,
  environ, stdin, ...) is defined at one address. It crashes inside getenv
  before main, like the NotesAnkify v1.0.0 Linux package (issue 28).
- `zig014-ok`: linked by zig 0.14.1. Prints HOME and exits normally.
