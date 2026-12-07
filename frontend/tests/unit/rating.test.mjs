// Unit tests untuk toggle rating (fitur 30).
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { nextRating } from '../../src/lib/rating.ts';

test('nextRating: toggle 👍/👎', () => {
  assert.equal(nextRating(0, 1), 1);
  assert.equal(nextRating(1, 1), 0);
  assert.equal(nextRating(0, -1), -1);
  assert.equal(nextRating(-1, -1), 0);
  assert.equal(nextRating(1, -1), -1);
  assert.equal(nextRating(-1, 1), 1);
  assert.equal(nextRating(1, 0), 0);
  assert.equal(nextRating(0, 5), 0);
});
