import { huks } from '@kit.UniversalKeystoreKit';
import { cryptoFramework } from '@kit.CryptoArchitectureKit';
import { fileIo } from '@kit.CoreFileKit';
import { util } from '@kit.ArkTS';

const KEY = 'xdial.acceptance.selection.v1';
const FILE = '/vpn-profile.json';
const MAX = 65536;
const NONCE = 12;
const TAG = 16;
const ENCRYPT = huks.HuksKeyPurpose.HUKS_KEY_PURPOSE_ENCRYPT;
const DECRYPT = huks.HuksKeyPurpose.HUKS_KEY_PURPOSE_DECRYPT;

function parameters(purpose: number): huks.HuksParam[] {
  return [
    { tag: huks.HuksTag.HUKS_TAG_ALGORITHM, value: huks.HuksKeyAlg.HUKS_ALG_AES },
    { tag: huks.HuksTag.HUKS_TAG_KEY_SIZE, value: huks.HuksKeySize.HUKS_AES_KEY_SIZE_256 },
    { tag: huks.HuksTag.HUKS_TAG_PURPOSE, value: purpose },
    { tag: huks.HuksTag.HUKS_TAG_BLOCK_MODE, value: huks.HuksCipherMode.HUKS_MODE_GCM },
    { tag: huks.HuksTag.HUKS_TAG_PADDING, value: huks.HuksKeyPadding.HUKS_PADDING_NONE }
  ];
}

// v1 = nonce || ciphertext || GCM tag. Never expose update output before finish succeeds.
async function crypt(input: Uint8Array, nonce: Uint8Array, tag?: Uint8Array): Promise<Uint8Array> {
  const props = parameters(tag ? DECRYPT : ENCRYPT);
  props.push({ tag: huks.HuksTag.HUKS_TAG_NONCE, value: nonce });
  if (tag) props.push({ tag: huks.HuksTag.HUKS_TAG_AE_TAG, value: tag });
  const session = await huks.initSession(KEY, { properties: props });
  const output = new Uint8Array(input.length + (tag ? 0 : NONCE + TAG));
  let offset = 0;
  if (!tag) {
    output.set(nonce);
    offset = NONCE;
  }
  try {
    for (let i = 0; i < input.length; i += 4096) {
      const options: huks.HuksOptions = { properties: props, inData: input.slice(i, i + 4096) };
      const result = i + 4096 < input.length ? await huks.updateSession(session.handle, options) :
        await huks.finishSession(session.handle, options);
      if (result.outData) {
        output.set(result.outData, offset);
        offset += result.outData.length;
      }
    }
    if (offset !== output.length) throw new Error('Incomplete profile');
    return output;
  } catch {
    output.fill(0);
    try { await huks.abortSession(session.handle, { properties: [] }); } catch {}
    throw new Error('Profile authentication failed');
  }
}

async function read(path: string, limit: number): Promise<Uint8Array> {
  const file = await fileIo.open(path, fileIo.OpenMode.READ_ONLY);
  try {
    const buffer = new ArrayBuffer(limit + 1);
    let size = 0;
    while (size <= limit) {
      const chunk = new ArrayBuffer(limit + 1 - size);
      const count = await fileIo.read(file.fd, chunk);
      if (!count) break;
      new Uint8Array(buffer).set(new Uint8Array(chunk, 0, count), size);
      size += count;
    }
    if (!size || size > limit) throw new Error('Invalid profile size');
    return new Uint8Array(buffer, 0, size);
  } finally {
    await fileIo.close(file);
  }
}

// Bind the encrypted choice to the exact acceptance document. Neither the
// Profile nor its digest is persisted in plaintext by this adapter.
const CHOICE = '/acceptance-selection.v1.gcm';
const VERSION_SIZE = 32;
const RECORD_SIZE = VERSION_SIZE + 4;

export class SessionProfile {
  profile: string = '';
  version: Uint8Array = new Uint8Array(0);
  selection: number = 0;
}

export async function loadSessionProfile(dir: string): Promise<SessionProfile> {
  const session = new SessionProfile();
  const bytes = await read(dir + FILE, MAX);
  try {
    session.profile = util.TextDecoder.create('utf-8', { fatal: true }).decodeToString(bytes);
    const hash = cryptoFramework.createMd('SHA256');
    await hash.update({ data: bytes });
    session.version = (await hash.digest()).data;
  } finally {
    bytes.fill(0);
  }
  if (fileIo.accessSync(dir + CHOICE)) {
    const record = await read(dir + CHOICE, NONCE + RECORD_SIZE + TAG);
    if (record.length !== NONCE + RECORD_SIZE + TAG) throw new Error('Invalid selection');
    let choice: Uint8Array;
    try {
      choice = await crypt(record.slice(NONCE, -TAG), record.slice(0, NONCE), record.slice(-TAG));
    } catch {
      throw new Error('selection decryption failed');
    }
    if (session.version.every((value, index) => value === choice[index])) {
      session.selection = new DataView(choice.buffer).getUint32(VERSION_SIZE);
    }
  }
  return session;
}

export async function saveSelection(dir: string, version: Uint8Array, selection: number,
  current: () => boolean): Promise<void> {
  if (!await huks.hasKeyItem(KEY, { properties: [] })) {
    await huks.generateKeyItem(KEY, { properties: parameters(ENCRYPT | DECRYPT) });
  }
  const data = new Uint8Array(RECORD_SIZE);
  data.set(version);
  new DataView(data.buffer).setUint32(VERSION_SIZE, selection);
  const nonce = await cryptoFramework.createRandom().generateRandom(NONCE);
  const sealed = await crypt(data, nonce.data);
  const tmp = dir + CHOICE + '.' + util.generateRandomUUID();
  try {
    const file = await fileIo.open(tmp, fileIo.OpenMode.CREATE | fileIo.OpenMode.WRITE_ONLY);
    try {
      if (await fileIo.write(file.fd, sealed.buffer) !== sealed.length) throw new Error('Short selection write');
      await fileIo.fsync(file.fd);
    } finally {
      await fileIo.close(file);
    }
    if (current()) fileIo.renameSync(tmp, dir + CHOICE);
  } finally {
    if (fileIo.accessSync(tmp)) fileIo.unlinkSync(tmp);
  }
}
