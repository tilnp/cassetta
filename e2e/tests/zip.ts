// A minimal zip writer for test fixtures (no binary fixtures in the repository): stored entries, no zip64, no
// comment, the shape ADR-0018's reader accepts.
const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(data: Buffer): number {
  let c = 0xffffffff;
  for (const b of data) c = (crcTable[(c ^ b) & 0xff] ?? 0) ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

export function zip(entries: [string, string][]): Buffer {
  const locals: Buffer[] = [];
  const centrals: Buffer[] = [];
  let offset = 0;
  const dosDate = (1 << 5) | 1; // 1980-01-01
  for (const [name, text] of entries) {
    const nameBytes = Buffer.from(name, "utf8");
    const data = Buffer.from(text, "utf8");
    const crc = crc32(data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4); // version needed
    local.writeUInt16LE(0, 6); // flags
    local.writeUInt16LE(0, 8); // stored
    local.writeUInt16LE(0, 10); // time
    local.writeUInt16LE(dosDate, 12);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(nameBytes.length, 26);
    local.writeUInt16LE(0, 28);
    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(20, 4); // version made by
    central.writeUInt16LE(20, 6);
    central.writeUInt16LE(0, 8);
    central.writeUInt16LE(0, 10);
    central.writeUInt16LE(0, 12);
    central.writeUInt16LE(dosDate, 14);
    central.writeUInt32LE(crc, 16);
    central.writeUInt32LE(data.length, 20);
    central.writeUInt32LE(data.length, 24);
    central.writeUInt16LE(nameBytes.length, 28);
    central.writeUInt32LE(offset, 42);
    locals.push(local, nameBytes, data);
    centrals.push(central, nameBytes);
    offset += local.length + nameBytes.length + data.length;
  }
  const dir = Buffer.concat(centrals);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(dir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, dir, end]);
}

// coverRelease is the release whose cover the listens name: the fake Cover Art Archive has every release's.
const coverRelease = "eeeeeeee-0000-4000-8000-00000000caa1";

// lbExport is a ListenBrainz export of user with the fake ListenBrainz's listens (cmd/cassetta/fakelb_e2e.go): the
// same identities, so a later sync finds nothing new.
export function lbExport(user: string): Buffer {
  const lines = [0, 1, 2].map((i) =>
    JSON.stringify({
      listened_at: 1_700_000_000 + i * 300,
      recording_msid: `e2e-msid-${String(i)}`,
      track_metadata: {
        artist_name: "E2E Artist",
        track_name: `Song ${String(i + 1)}`,
        release_name: "E2E Album",
        additional_info: {},
        mbid_mapping: {
          recording_mbid: `eeeeeeee-0000-4000-8000-${String(i + 1).padStart(12, "0")}`,
          release_mbid: coverRelease,
          caa_release_mbid: coverRelease,
        },
      },
    }),
  );
  return zip([
    ["user.json", JSON.stringify({ username: user })],
    ["listens/2023/11.jsonl", lines.join("\n") + "\n"],
  ]);
}

// oneMoreListen is an export of user with one listen that lbExport doesn't have.
export function oneMoreListen(user: string): Buffer {
  const listen = {
    listened_at: 1_700_100_000,
    recording_msid: "e2e-msid-more",
    track_metadata: {
      artist_name: "Another Artist",
      track_name: "Another Song",
      additional_info: {},
    },
  };
  return zip([
    ["user.json", JSON.stringify({ username: user })],
    ["listens/2023/11.jsonl", JSON.stringify(listen) + "\n"],
  ]);
}
