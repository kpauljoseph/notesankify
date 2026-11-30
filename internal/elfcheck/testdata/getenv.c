#include <stdio.h>
#include <stdlib.h>

int main(void) {
    const char *home = getenv("HOME");
    fprintf(stderr, "HOME=%s\n", home ? home : "(null)");
    return 0;
}
