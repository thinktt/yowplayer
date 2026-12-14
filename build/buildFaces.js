// Extract Chessmaster face BMPs into dist/faces

// This script is currently unused
// If you use it, use the Chessmaster 10 face assets instead of Chessmaster 11
// Look for Data/TData/faces.idx and Data/TData/faces.dat in the CM10 install
// Copy them to assets/faces.idx and assets/faces.dat before running the script

const fs = require('node:fs');
const path = require('node:path');

/*
 * PKWARE DCL binary-mode decoder adapted from zlib's contrib/blast (version 1.3).
 * https://github.com/madler/zlib/tree/master/contrib/blast
 *
  Copyright (C) 2003, 2012, 2013 Mark Adler

  This software is provided 'as-is', without any express or implied
  warranty.  In no event will the author be held liable for any damages
  arising from the use of this software.

  Permission is granted to anyone to use this software for any purpose,
  including commercial applications, and to alter it and redistribute it
  freely, subject to the following restrictions:
  1. The origin of this software must not be misrepresented; you must not
     claim that you wrote the original software. If you use this software
     in a product, an acknowledgment in the product documentation would be
     appreciated but is not required.
  2. Altered source versions must be plainly marked as such, and must not be
     misrepresented as being the original software.
  3. This notice may not be removed or altered from any source distribution.
  Mark Adler    madler@alumni.caltech.edu
 */

function codeTable(runs) {
  const groups = Array.from({ length: 9 }, () => []);
  let symbol = 0;
  for (const run of runs) {
    for (let i = 0; i <= (run >>> 4); i++) {
      groups[run & 15].push(symbol++);
    }
  }
  return groups;
}

const lengthCodes = codeTable([2, 35, 36, 53, 38, 23]);
const distanceCodes = codeTable([2, 20, 53, 230, 247, 151, 248]);
const copyLengths = [3, 2, 4, 5, 6, 7, 8, 9, 10, 12, 16, 24, 40, 72, 136, 264];

function decompress(input, size) {
  let offset = 0;
  let buffer = 0;
  let available = 0;

  function bits(count) {
    while (available < count) {
      if (offset === input.length) throw Error('truncated compressed image');
      buffer |= input[offset++] << available;
      available += 8;
    }
    const value = buffer & ((1 << count) - 1);
    buffer >>>= count;
    available -= count;
    return value;
  }

  function symbol(groups) {
    let code = 0;
    let first = 0;
    for (let width = 1; width < groups.length; width++) {
      code = (code << 1) | (bits(1) ^ 1);
      const group = groups[width];
      if (code - first < group.length) return group[code - first];
      first = (first + group.length) << 1;
    }
    throw Error('invalid compressed image code');
  }

  const mode = bits(8);
  const dictionaryBits = bits(8);
  if (mode !== 0 || dictionaryBits < 4 || dictionaryBits > 6) {
    throw Error('unsupported compressed image header');
  }

  const output = Buffer.alloc(size);
  let written = 0;
  for (;;) {
    if (bits(1) === 0) {
      if (written === size) throw Error('image exceeds its declared size');
      output[written++] = bits(8);
      continue;
    }

    const choice = symbol(lengthCodes);
    const length = copyLengths[choice] + bits(Math.max(choice - 7, 0));
    if (length === 519) break;

    const width = length === 2 ? 2 : dictionaryBits;
    const distance = (symbol(distanceCodes) << width) + bits(width) + 1;
    if (distance > written || written + length > size) {
      throw Error('invalid compressed image back-reference');
    }
    for (let i = 0; i < length; i++) {
      output[written] = output[written - distance];
      written++;
    }
  }

  if (written !== size) throw Error('image did not match its declared size');
  return output;
}

function readFaces(index, data) {
  const headerSize = 32;
  const recordSize = 80;
  const nameSize = 64;
  if ([index, data].some(file =>
    file.length < headerSize ||
    file.readUInt32LE(0) !== headerSize ||
    file.toString('ascii', 4, 20) !== 'ChessmasterDat01'
  )) {
    throw Error('invalid Chessmaster face archive header');
  }

  const count = index.readUInt32LE(20);
  if (index.length !== headerSize + count * recordSize || count !== data.readUInt32LE(20)) {
    throw Error('face archive record count does not match its header');
  }

  const faces = new Map();
  const names = new Set();
  for (let record = headerSize; record < index.length; record += recordSize) {
    const name = index.subarray(record, record + nameSize).toString('latin1').split('\0', 1)[0];
    if (!/^[^/\\:\x00-\x1f]+\.bmp$/i.test(name) || names.has(name.toLowerCase())) {
      throw Error(`invalid or duplicate face filename: ${JSON.stringify(name)}`);
    }

    const entry = record + nameSize;
    if (index.toString('ascii', entry, entry + 4) !== 'PKZP') {
      throw Error(`unexpected archive format for ${name}`);
    }
    const start = index.readUInt32LE(entry + 4);
    const size = index.readUInt32LE(entry + 8);
    const packedSize = index.readUInt32LE(entry + 12);
    if (start < headerSize || start + packedSize > data.length ||
        size < 54 || size > packedSize * 519) {
      throw Error(`invalid archive entry for ${name}`);
    }

    const bmp = decompress(data.subarray(start, start + packedSize), size);
    if (bmp.toString('ascii', 0, 2) !== 'BM' || bmp.readUInt32LE(2) !== bmp.length) {
      throw Error(`invalid BMP header for ${name}`);
    }
    faces.set(name, bmp);
    names.add(name.toLowerCase());
  }
  return faces;
}

const faces = readFaces(fs.readFileSync('assets/faces.idx'), fs.readFileSync('assets/faces.dat'));
const outputDir = 'dist/faces';
fs.mkdirSync(outputDir, { recursive: true });
for (const [name, bmp] of faces) {
  fs.writeFileSync(path.join(outputDir, name), bmp);
}
console.log(`Extracted ${faces.size} BMP files to ${outputDir}`);
