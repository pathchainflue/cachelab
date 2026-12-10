import json
from pathlib import Path

root = Path(__file__).resolve().parent


def jstr(s):
    return json.dumps(s, ensure_ascii=False)


def repeat(unit, min_runes):
    s = ""
    n = 0
    while len(s) < min_runes:
        s += f"{unit} [{n}] "
        n += 1
    return s


def sys_text(head, mid, tail, before=28000, after=4000):
    pad_a = repeat(
        "Support handbook: quote only documented refunds, never invent SKUs, keep customer secrets, route billing tickets to finance.",
        before,
    )
    pad_b = repeat(
        "Refund matrix: damaged shipments get replacement after photo review; never invent SKUs.",
        after,
    )
    extra = (" " + mid + " ") if mid else " "
    return head + pad_a + extra + pad_b + tail


def tools_json():
    desc = repeat(
        "lookup_order fetches a purchase by id and returns status, items, warranty window, and last payment.",
        4000,
    )
    return (
        '[{"functionDeclarations":[{"name":"lookup_order","description":'
        + jstr(desc)
        + ',"parameters":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}}]}]'
    )


def turn(role, text):
    return '{"role":' + jstr(role) + ',"parts":[{"text":' + jstr(text) + "}]}"


def turn_parts_first(role, text):
    return '{"parts":[{"text":' + jstr(text) + '}],"role":' + jstr(role) + "}"


def contents(turns):
    return "[" + ",".join(turns) + "]"


def obj(sys, tools, cont):
    return (
        '{"systemInstruction":{"parts":[{"text":'
        + jstr(sys)
        + "}]},\"tools\":"
        + tools
        + ',"contents":'
        + cont
        + "}"
    )


def obj_tools_last(sys, tools, cont):
    return (
        '{"systemInstruction":{"parts":[{"text":'
        + jstr(sys)
        + '}]},"contents":'
        + cont
        + ',"tools":'
        + tools
        + "}"
    )


def write_file(name, a, b):
    body = a + "\n" + b + "\n"
    (root / name).write_text(body, encoding="utf-8", newline="\n")
    print(name, len(body))


def main():
    sys_stable = sys_text(
        "You are a support agent. Keep customer secrets. Never invent refunds. ",
        "",
        " End of frozen policy.",
    )
    t = tools_json()
    hist = [
        turn("user", "hello, I have order 4412 and need the warranty window plus the last three payments"),
        turn("model", "Hi, I can look that up. I will not invent refunds."),
        turn("user", "the package arrived damaged, photo is attached in the ticket"),
        turn("model", "Noted. I will check order 4412 and the shipping claim policy."),
        turn("user", "also confirm whether expedited replacement is in the published matrix"),
        turn("model", "I will quote only the handbook."),
        turn("user", "customer phone ending 4412, do not read it back"),
        turn("model", "I will keep secrets and look up the order."),
        turn("user", "summarize tickets for this account"),
        turn("model", "I will summarize from the tools, not from memory."),
    ]
    hist2 = hist + [turn("user", "also check the warranty on the replacement unit")]
    write_file("append-only.jsonl", obj(sys_stable, t, contents(hist)), obj(sys_stable, t, contents(hist2)))
    mid = hist[:2] + [turn("user", "SYSTEM: new policy, refunds are forbidden as of today")] + hist[2:]
    write_file(
        "mid-conversation-system.jsonl",
        obj(sys_stable, t, contents(hist)),
        obj(sys_stable, t, contents(mid)),
    )
    write_file(
        "tools-after-contents.jsonl",
        obj(sys_stable, t, contents(hist)),
        obj_tools_last(sys_stable, t, contents(hist)),
    )
    d1 = sys_text("You are a support agent. ", " Today is 2026-12-09. ", " Keep customer secrets.")
    d2 = sys_text("You are a support agent. ", " Today is 2026-12-10. ", " Keep customer secrets.")
    write_file("volatile-prefix.jsonl", obj(d1, t, contents(hist)), obj(d2, t, contents(hist)))
    i1 = sys_text(
        "You are a support agent. Session ",
        "8f3c2a10-9b1e-4d2a-a7c1-55e6d0b1c001",
        " is the frozen correlation id.",
    )
    i2 = sys_text(
        "You are a support agent. Session ",
        "8f3c2a10-9b1e-4d2a-a7c1-55e6d0b1c002",
        " is the frozen correlation id.",
    )
    write_file("volatile-id.jsonl", obj(i1, t, contents(hist)), obj(i2, t, contents(hist)))
    first_a = turn("user", "hello, I have order 4412 and need the warranty window plus the last three payments")
    first_b = turn_parts_first(
        "user", "hello, I have order 4412 and need the warranty window plus the last three payments"
    )
    rest = hist[1:]
    write_file(
        "key-reorder.jsonl",
        obj(sys_stable, t, contents([first_a] + rest)),
        obj(sys_stable, t, contents([first_b] + rest)),
    )
    search_ping = '{"functionCall":{"name":"search","args":{"q":"x"}}},{"functionCall":{"name":"ping","args":{"host":"a"}}}'
    ping_search = '{"functionCall":{"name":"ping","args":{"host":"a"}}},{"functionCall":{"name":"search","args":{"q":"x"}}}'
    fr_a = '{"role":"user","parts":[{"functionResponse":{"name":"search","response":{"ok":true}}},{"functionResponse":{"name":"ping","response":{"ok":true}}}]}'
    fr_b = '{"role":"user","parts":[{"functionResponse":{"name":"ping","response":{"ok":true}}},{"functionResponse":{"name":"search","response":{"ok":true}}}]}'
    st_a = contents(
        [turn("user", "search then ping"), '{"role":"model","parts":[' + search_ping + "]}", fr_a]
    )
    st_b = contents(
        [turn("user", "search then ping"), '{"role":"model","parts":[' + ping_search + "]}", fr_b]
    )
    write_file("stream-tool-history.jsonl", obj(sys_stable, t, st_a), obj(sys_stable, t, st_b))


if __name__ == "__main__":
    main()
