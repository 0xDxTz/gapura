import { expect, test } from 'vitest'
import { readWarning } from '../src/pages/admin/nodes/isolation'

test('takes the command out of a warning', () => {
  expect(readWarning('Servers stop when ana logs out. To fix it run: sudo loginctl enable-linger ana')).toEqual({
    text: 'Servers stop when ana logs out.',
    command: 'sudo loginctl enable-linger ana',
    then: undefined,
  })
  const long = "CPU limits are not enforced. To fix it run: sudo mkdir -p /a && printf 'x\\n' | sudo tee /a/b.conf && sudo systemctl daemon-reload, then log in again."
  expect(readWarning(long)).toEqual({
    text: 'CPU limits are not enforced.',
    command: "sudo mkdir -p /a && printf 'x\\n' | sudo tee /a/b.conf && sudo systemctl daemon-reload",
    then: 'then log in again',
  })
  expect(readWarning('Games are not isolated: bwrap is missing.')).toEqual({ text: 'Games are not isolated: bwrap is missing.' })
})
