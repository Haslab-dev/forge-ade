#include <stdint.h>
#include <stdio.h>
#include <string.h>

static char g_line[16384];

int64_t forge_mcp_read_line_kind(void) {
    if (!fgets(g_line, sizeof(g_line), stdin)) return 0; // EOF
    if (strstr(g_line, "initialize")) return 1;
    if (strstr(g_line, "tools/list")) return 2;
    if (strstr(g_line, "tools/call")) return 3;
    return 4;
}

void forge_mcp_write_line(const char *s) {
    if (!s) return;
    fputs(s, stdout);
    fputc('\n', stdout);
    fflush(stdout);
}
