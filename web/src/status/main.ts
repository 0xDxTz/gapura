/**
 * The public page of one server, /status/<slug>. A build of its own (status.html):
 * strangers on a phone should not download a control panel to see whether a
 * game is up. So nothing here may import the app's text, session or router.
 */
import { mount } from 'svelte'
import '../styles/global.css'
import Status from './Status.svelte'
import { slugOf } from './slug'

mount(Status, { target: document.getElementById('app')!, props: { slug: slugOf(location.pathname) ?? '' } })
