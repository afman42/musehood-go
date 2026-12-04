// Parser Markdown untuk teks chat: hasil parse dirender sebagai elemen
// Svelte (bukan HTML mentah), jadi tidak ada permukaan XSS. Mendukung
// sintaks dasar lengkap: paragraf, heading ATX + setext, bold/italic/
// strike (termasuk __ dan ***), kode inline (termasuk backtick ganda)
// & blok (fence ``` / ~~~ + indentasi 4 spasi), blockquote (termasuk
// kelanjutan malas), daftar ul/ol bersarang + checkbox + nomor awal,
// tabel GFM, tautan (termasuk judul + teks berformat), gambar,
// autolink <url> dan URL polos, garis horizontal, dan escape.

export type Inline =
  | { type: 'text'; text: string }
  | { type: 'strong' | 'em' | 'del'; children: Inline[] }
  | { type: 'code'; text: string }
  | { type: 'link'; children: Inline[]; href: string; title?: string }
  | { type: 'image'; alt: string; src: string; title?: string };

export type ListItem = {
  children: Inline[];
  checked?: boolean;
  blocks: Block[];
};

export type Block =
  | { type: 'p'; children: Inline[] }
  | { type: 'h'; level: number; children: Inline[] }
  | { type: 'code'; text: string; lang: string }
  | { type: 'quote'; blocks: Block[] }
  | { type: 'ul'; items: ListItem[] }
  | { type: 'ol'; items: ListItem[]; start: number }
  | { type: 'table'; header: Inline[][]; aligns: (string | null)[]; rows: Inline[][][] }
  | { type: 'hr' };

const FENCE_OPEN = /^(\s{0,3})(`{3,}|~{3,})(.*)$/;
const HEADING = /^\s{0,3}(#{1,6})\s+(.*)$/;
const HR = /^\s{0,3}([-*_])(\s*\1){2,}\s*$/;
const QUOTE = /^\s{0,3}>/;
const SETEXT_H1 = /^\s{0,3}=+\s*$/;
const SETEXT_H2 = /^\s{0,3}-+\s*$/;
const INDENTED_CODE = /^(\t| {4})/;
const TABLE_DELIM_CELL = /^:?-{1,}:?$/;

type ListMatch = {
  indent: number;
  ordered: boolean;
  num: number;
  markerLen: number;
  contentStart: number;
  content: string;
};

function indentOf(line: string): number {
  let n = 0;
  for (const ch of line) {
    if (ch === ' ') n++;
    else if (ch === '\t') n += 4 - (n % 4);
    else break;
  }
  return n;
}

function dedent(line: string, cols: number): string {
  let n = 0;
  let i = 0;
  while (i < line.length && n < cols) {
    if (line[i] === ' ') { n++; i++; }
    else if (line[i] === '\t') { n += 4 - (n % 4); i++; }
    else break;
  }
  return line.slice(i);
}

function matchListItem(line: string): ListMatch | null {
  const m = /^([ \t]*)([-*+]|\d{1,9}[.)])([ \t]+|$)(.*)$/.exec(line);
  if (!m) return null;
  const indent = indentOf(m[1]);
  const marker = m[2];
  const ordered = /\d/.test(marker[0]);
  const spaces = m[3].length;
  const contentStart = indent + marker.length + (spaces >= 1 && spaces <= 4 ? spaces : 1);
  return {
    indent,
    ordered,
    num: ordered ? parseInt(marker, 10) : 0,
    markerLen: marker.length,
    contentStart,
    content: m[4],
  };
}

function splitTableRow(line: string): string[] {
  const cells: string[] = [];
  let cur = '';
  let i = 0;
  const s = line.trim();
  while (i < s.length) {
    const ch = s[i];
    if (ch === '\\' && s[i + 1] === '|') { cur += '|'; i += 2; continue; }
    if (ch === '`') {
      // Pipa di dalam kode inline bukan pemisah sel. Penutup harus
      // sepanjang run backtick pembuka (kode ``a|b`` tidak terbelah).
      let run = 0;
      while (s[i + run] === '`') run++;
      const close = s.indexOf('`'.repeat(run), i + run);
      if (close > i) { cur += s.slice(i, close + run); i = close + run; continue; }
    }
    if (ch === '|') { cells.push(cur); cur = ''; i++; continue; }
    cur += ch;
    i++;
  }
  cells.push(cur);
  // Pipa pembuka/penutup menghasilkan sel kosong di tepi — buang.
  if (cells.length > 1 && cells[0].trim() === '' && s.startsWith('|')) cells.shift();
  if (cells.length > 1 && cells[cells.length - 1].trim() === '' && s.endsWith('|')) cells.pop();
  return cells.map(c => c.trim());
}

function parseTableDelimiter(line: string): (string | null)[] | null {
  if (!line.includes('-')) return null;
  const cells = splitTableRow(line);
  if (cells.length === 0) return null;
  const aligns: (string | null)[] = [];
  for (const cell of cells) {
    if (!TABLE_DELIM_CELL.test(cell)) return null;
    const left = cell.startsWith(':');
    const right = cell.endsWith(':');
    aligns.push(left && right ? 'center' : right ? 'right' : left ? 'left' : null);
  }
  return aligns;
}

function isTableStart(lines: string[], i: number): boolean {
  return i + 1 < lines.length && lines[i].includes('|') && parseTableDelimiter(lines[i + 1]) !== null;
}

function startsBlock(line: string): boolean {
  return FENCE_OPEN.test(line) || HEADING.test(line) || HR.test(line) || QUOTE.test(line) || matchListItem(line) !== null;
}

// Cache hasil parse per teks: bubble yang sama tidak di-parse ulang
// setiap render. Hasil parse diperlakukan sebagai immutable oleh
// perender, jadi aman dipakai bersama.
const parseCache = new Map<string, Block[]>();
const PARSE_CACHE_MAX = 1000;

// Batas kedalaman rekursi blok (kutipan/daftar bersarang). Tanpa batas,
// teks berisi ribuan tanda '>' membuat parser rekursif meledakkan
// stack (RangeError) saat render. Melewati batas ini, isi diperlakukan
// sebagai paragraf polos.
const MAX_BLOCK_DEPTH = 32;

export function parseMarkdown(text: string): Block[] {
  const hit = parseCache.get(text);
  if (hit) return hit;
  const blocks = parseMarkdownUncached(text);
  if (parseCache.size >= PARSE_CACHE_MAX) parseCache.clear();
  parseCache.set(text, blocks);
  return blocks;
}

function parseList(lines: string[], start: number, depth: number): { block: Block; next: number } {
  const first = matchListItem(lines[start])!;
  const ordered = first.ordered;
  const baseIndent = first.indent;
  const items: ListItem[] = [];
  let i = start;
  while (i < lines.length) {
    const m = matchListItem(lines[i]);
    if (!m || m.ordered !== ordered || m.indent < baseIndent || m.indent > baseIndent + 3) break;
    const contentIndent = m.contentStart;
    let firstContent = m.content;
    let checked: boolean | undefined;
    const task = /^\[([ xX])\](\s+|$)/.exec(firstContent);
    if (task && !ordered) {
      checked = task[1].toLowerCase() === 'x';
      firstContent = firstContent.slice(task[0].length);
    }
    const itemLines: string[] = [firstContent];
    let j = i + 1;
    while (j < lines.length) {
      const ln = lines[j];
      if (ln.trim() === '') {
        // Baris kosong: item berlanjut bila baris berikut ter-indentasi
        // cukup, atau item berikutnya pada level yang sama.
        let k = j + 1;
        while (k < lines.length && lines[k].trim() === '') k++;
        if (k >= lines.length) { j = k; break; }
        const nm = matchListItem(lines[k]);
        if (indentOf(lines[k]) >= contentIndent || (nm && nm.ordered === ordered && nm.indent >= baseIndent && nm.indent <= baseIndent + 3)) {
          itemLines.push('');
          j++;
          continue;
        }
        break;
      }
      if (indentOf(ln) >= contentIndent) { itemLines.push(dedent(ln, contentIndent)); j++; continue; }
      const nm = matchListItem(ln);
      if (nm && nm.indent >= baseIndent && nm.indent <= baseIndent + 3) break;
      if (startsBlock(ln)) break;
      // Kelanjutan malas: teks paragraf yang membungkus ke baris berikut.
      itemLines.push(ln.trim());
      j++;
    }
    const inner: Block[] = depth >= MAX_BLOCK_DEPTH
      ? [{ type: 'p', children: parseInline(itemLines.join('\n')) }]
      : parseMarkdownUncached(itemLines.join('\n'), depth + 1);
    let children: Inline[] = [];
    let rest = inner;
    if (inner.length > 0 && inner[0].type === 'p') {
      children = (inner[0] as { children: Inline[] }).children;
      rest = inner.slice(1);
    }
    const item: ListItem = { children, blocks: rest };
    if (checked !== undefined) item.checked = checked;
    items.push(item);
    i = j;
    // Lewati baris kosong antar-item (daftar longgar tetap satu daftar).
    let k = i;
    while (k < lines.length && lines[k].trim() === '') k++;
    const nm = k < lines.length ? matchListItem(lines[k]) : null;
    if (nm && nm.ordered === ordered && nm.indent >= baseIndent && nm.indent <= baseIndent + 3) i = k;
    else break;
  }
  const block: Block = ordered ? { type: 'ol', items, start: first.num } : { type: 'ul', items };
  return { block, next: i };
}

function parseMarkdownUncached(text: string, depth = 0): Block[] {
  const lines = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n');
  const blocks: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.trim() === '') { i++; continue; }
    const fence = FENCE_OPEN.exec(line);
    if (fence && !(fence[2][0] === '`' && fence[3].includes('`'))) {
      const markerChar = fence[2][0];
      const markerLen = fence[2].length;
      const info = fence[3].trim();
      const lang = info === '' ? '' : info.split(/\s+/)[0];
      const closeRe = new RegExp(`^\\s{0,3}${markerChar === '`' ? '`' : '~'}{${markerLen},}\\s*$`);
      const buf: string[] = [];
      i++;
      while (i < lines.length && !closeRe.test(lines[i])) { buf.push(lines[i]); i++; }
      i++;
      blocks.push({ type: 'code', text: buf.join('\n'), lang });
      continue;
    }
    const heading = HEADING.exec(line);
    if (heading) {
      const content = heading[2].trim().replace(/\s+#+\s*$/, '');
      blocks.push({ type: 'h', level: heading[1].length, children: parseInline(content) });
      i++;
      continue;
    }
    if (HR.test(line)) { blocks.push({ type: 'hr' }); i++; continue; }
    if (isTableStart(lines, i)) {
      const aligns = parseTableDelimiter(lines[i + 1])!;
      const headerCells = splitTableRow(line);
      const width = headerCells.length;
      const header = headerCells.map(c => parseInline(c));
      const rows: Inline[][][] = [];
      i += 2;
      while (i < lines.length && lines[i].trim() !== '' && lines[i].includes('|')) {
        const cells = splitTableRow(lines[i]);
        while (cells.length < width) cells.push('');
        rows.push(cells.slice(0, width).map(c => parseInline(c)));
        i++;
      }
      const normAligns = aligns.slice(0, width);
      while (normAligns.length < width) normAligns.push(null);
      blocks.push({ type: 'table', header, aligns: normAligns, rows });
      continue;
    }
    if (QUOTE.test(line)) {
      const buf: string[] = [];
      while (i < lines.length) {
        const ln = lines[i];
        if (QUOTE.test(ln)) { buf.push(ln.replace(/^\s{0,3}>\s?/, '')); i++; continue; }
        // Kelanjutan malas: baris paragraf tanpa tanda > yang meneruskan
        // baris kutipan sebelumnya yang tidak kosong.
        if (ln.trim() !== '' && buf.length > 0 && buf[buf.length - 1].trim() !== '' && !startsBlock(ln)) {
          buf.push(ln);
          i++;
          continue;
        }
        break;
      }
      const inner: Block[] = depth >= MAX_BLOCK_DEPTH
        ? [{ type: 'p', children: parseInline(buf.join('\n')) }]
        : parseMarkdownUncached(buf.join('\n'), depth + 1);
      blocks.push({ type: 'quote', blocks: inner });
      continue;
    }
    if (matchListItem(line)) {
      const { block, next } = parseList(lines, i, depth);
      blocks.push(block);
      i = next;
      continue;
    }
    if (INDENTED_CODE.test(line)) {
      const buf: string[] = [];
      while (i < lines.length && (INDENTED_CODE.test(lines[i]) || lines[i].trim() === '')) {
        buf.push(lines[i].trim() === '' ? '' : dedent(lines[i], 4));
        i++;
      }
      while (buf.length > 0 && buf[buf.length - 1] === '') buf.pop();
      blocks.push({ type: 'code', text: buf.join('\n'), lang: '' });
      continue;
    }
    const buf = [line];
    i++;
    let setextLevel = 0;
    while (i < lines.length && lines[i].trim() !== '') {
      if (SETEXT_H1.test(lines[i])) { setextLevel = 1; i++; break; }
      if (SETEXT_H2.test(lines[i])) { setextLevel = 2; i++; break; }
      if (startsBlock(lines[i]) || isTableStart(lines, i)) break;
      buf.push(lines[i]);
      i++;
    }
    if (setextLevel > 0) {
      blocks.push({ type: 'h', level: setextLevel, children: parseInline(buf.join('\n').trim()) });
    } else {
      blocks.push({ type: 'p', children: parseInline(buf.join('\n')) });
    }
  }
  return blocks;
}

function findEmClose(text: string, from: number): number {
  let idx = text.indexOf('*', from);
  while (idx >= 0) {
    if (text[idx + 1] === '*') { idx = text.indexOf('*', idx + 2); continue; }
    return idx;
  }
  return -1;
}

const SAFE_HREF = /^(https?:\/\/|mailto:)/i;
const SAFE_SRC = /^(https?:\/\/|\/(?!\/))/i;

type LinkDest = { href: string; title?: string; end: number };

// Parse tujuan tautan sesudah "](": <url> atau url dengan kurung
// seimbang, diikuti judul opsional "..." / '...' / (...), lalu ")".
function parseLinkDest(text: string, from: number): LinkDest | null {
  let i = from;
  while (i < text.length && /\s/.test(text[i])) i++;
  let href = '';
  if (text[i] === '<') {
    const end = text.indexOf('>', i + 1);
    if (end < 0) return null;
    href = text.slice(i + 1, end);
    i = end + 1;
  } else {
    let depth = 0;
    const start = i;
    while (i < text.length) {
      const ch = text[i];
      if (ch === '\\' && i + 1 < text.length) { i += 2; continue; }
      if (ch === '(') depth++;
      else if (ch === ')') { if (depth === 0) break; depth--; }
      else if (/\s/.test(ch)) break;
      i++;
    }
    href = text.slice(start, i);
  }
  if (href === '') return null;
  while (i < text.length && /\s/.test(text[i])) i++;
  let title: string | undefined;
  const q = text[i];
  if (q === '"' || q === "'") {
    const end = text.indexOf(q, i + 1);
    if (end < 0) return null;
    title = text.slice(i + 1, end);
    i = end + 1;
  } else if (q === '(') {
    const end = text.indexOf(')', i + 1);
    if (end < 0) return null;
    title = text.slice(i + 1, end);
    i = end + 1;
  }
  while (i < text.length && /\s/.test(text[i])) i++;
  if (text[i] !== ')') return null;
  return { href, title, end: i + 1 };
}

function trimAutolink(url: string): string {
  let u = url;
  for (;;) {
    const before = u;
    u = u.replace(/[.,;:!?'"”’]+$/, '');
    if (u.endsWith(')') && (u.split(')').length - 1) > (u.split('(').length - 1)) u = u.slice(0, -1);
    if (u.endsWith(']') && (u.split(']').length - 1) > (u.split('[').length - 1)) u = u.slice(0, -1);
    if (u === before) break;
  }
  return u;
}

function wordBoundaryBefore(text: string, i: number): boolean {
  return i === 0 || /[\s([{"'“‘]/.test(text[i - 1]);
}

function wordBoundaryAfter(text: string, i: number): boolean {
  return i >= text.length || /[\s.,;:!?)\]}"'”’]/.test(text[i]);
}

export function parseInline(text: string): Inline[] {
  const out: Inline[] = [];
  let plain = '';
  const flush = () => { if (plain) { out.push({ type: 'text', text: plain }); plain = ''; } };
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '\\' && i + 1 < text.length && /[!-/:-@\[-`{-~]/.test(text[i + 1])) {
      plain += text[i + 1];
      i += 2;
      continue;
    }
    if (ch === '`') {
      let run = 0;
      while (text[i + run] === '`') run++;
      const closer = '`'.repeat(run);
      const end = text.indexOf(closer, i + run);
      // Penutup harus run backtick yang sama panjangnya (bukan bagian
      // dari run yang lebih panjang).
      let valid = end > i + run || (end === i + run && run > 1);
      if (end >= 0 && text[end + run] === '`') valid = false;
      if (valid && end >= 0) {
        let code = text.slice(i + run, end).replace(/\n/g, ' ');
        if (code.length > 1 && code.startsWith(' ') && code.endsWith(' ') && code.trim() !== '') {
          code = code.slice(1, -1);
        }
        flush();
        out.push({ type: 'code', text: code });
        i = end + run;
        continue;
      }
      plain += closer;
      i += run;
      continue;
    }
    if (ch === '!' && text[i + 1] === '[') {
      const closeBracket = text.indexOf(']', i + 2);
      if (closeBracket > i + 1 && text[closeBracket + 1] === '(') {
        const dest = parseLinkDest(text, closeBracket + 2);
        if (dest && SAFE_SRC.test(dest.href)) {
          flush();
          const img: Inline = { type: 'image', alt: text.slice(i + 2, closeBracket), src: dest.href };
          if (dest.title !== undefined) img.title = dest.title;
          out.push(img);
          i = dest.end;
          continue;
        }
      }
    }
    if (ch === '[') {
      const closeBracket = text.indexOf(']', i + 1);
      if (closeBracket > i && text[closeBracket + 1] === '(') {
        const dest = parseLinkDest(text, closeBracket + 2);
        if (dest && SAFE_HREF.test(dest.href)) {
          flush();
          const link: Inline = { type: 'link', children: parseInline(text.slice(i + 1, closeBracket)), href: dest.href };
          if (dest.title !== undefined) link.title = dest.title;
          out.push(link);
          i = dest.end;
          continue;
        }
      }
    }
    if (ch === '<') {
      const auto = /^<((?:https?:\/\/|mailto:)[^<>\s]+)>/i.exec(text.slice(i));
      if (auto) {
        flush();
        out.push({ type: 'link', children: [{ type: 'text', text: auto[1] }], href: auto[1] });
        i += auto[0].length;
        continue;
      }
      const mail = /^<([A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})>/.exec(text.slice(i));
      if (mail) {
        flush();
        out.push({ type: 'link', children: [{ type: 'text', text: mail[1] }], href: `mailto:${mail[1]}` });
        i += mail[0].length;
        continue;
      }
    }
    if ((text.startsWith('http://', i) || text.startsWith('https://', i) || text.startsWith('www.', i)) && wordBoundaryBefore(text, i)) {
      let end = i;
      while (end < text.length && !/[\s<]/.test(text[end])) end++;
      const raw = trimAutolink(text.slice(i, end));
      if (raw.length > (raw.startsWith('www.') ? 4 : 7)) {
        flush();
        out.push({ type: 'link', children: [{ type: 'text', text: raw }], href: raw.startsWith('www.') ? `https://${raw}` : raw });
        i += raw.length;
        continue;
      }
    }
    if (text.startsWith('***', i)) {
      const end = text.indexOf('***', i + 3);
      if (end > i + 3) {
        flush();
        out.push({ type: 'strong', children: [{ type: 'em', children: parseInline(text.slice(i + 3, end)) }] });
        i = end + 3;
        continue;
      }
    }
    if (text.startsWith('**', i)) {
      const end = text.indexOf('**', i + 2);
      if (end > i + 2) { flush(); out.push({ type: 'strong', children: parseInline(text.slice(i + 2, end)) }); i = end + 2; continue; }
    }
    if (text.startsWith('~~', i)) {
      const end = text.indexOf('~~', i + 2);
      if (end > i + 2) { flush(); out.push({ type: 'del', children: parseInline(text.slice(i + 2, end)) }); i = end + 2; continue; }
    }
    if (text.startsWith('___', i) && wordBoundaryBefore(text, i)) {
      const end = text.indexOf('___', i + 3);
      if (end > i + 3 && wordBoundaryAfter(text, end + 3)) {
        flush();
        out.push({ type: 'strong', children: [{ type: 'em', children: parseInline(text.slice(i + 3, end)) }] });
        i = end + 3;
        continue;
      }
    }
    if (text.startsWith('__', i) && wordBoundaryBefore(text, i)) {
      const end = text.indexOf('__', i + 2);
      if (end > i + 2 && wordBoundaryAfter(text, end + 2)) {
        flush();
        out.push({ type: 'strong', children: parseInline(text.slice(i + 2, end)) });
        i = end + 2;
        continue;
      }
    }
    if (ch === '*') {
      const end = findEmClose(text, i + 1);
      if (end > i + 1) { flush(); out.push({ type: 'em', children: parseInline(text.slice(i + 1, end)) }); i = end + 1; continue; }
    }
    if (ch === '_' && wordBoundaryBefore(text, i)) {
      const end = text.indexOf('_', i + 1);
      if (end > i && wordBoundaryAfter(text, end + 1)) {
        flush();
        out.push({ type: 'em', children: parseInline(text.slice(i + 1, end)) });
        i = end + 1;
        continue;
      }
    }
    plain += ch;
    i++;
  }
  flush();
  return out;
}
