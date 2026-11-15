import './index.css';
import React from 'react';
import {Composition} from 'remotion';
import {Pembuka} from './Pembuka';
import {Arsitektur} from './Arsitektur';
import {Bab} from './Bab';
import {Penutup} from './Penutup';
import {FPS, partFrames} from './vo';
import {H, W} from './parts';

// Satu komposisi per segmen; assemble.mjs menyambungnya dengan rekaman s1..s5 dan menaruh narasi.
const SEG = [
  {id: 'pembuka', component: Pembuka},
  {id: 'arsitektur', component: Arsitektur},
  ...[1, 2, 3, 4, 5].map((n) => ({id: `bab${n}`, component: () => <Bab n={n} />})),
  {id: 'penutup', component: Penutup},
];

export const RemotionRoot: React.FC = () => (
  <>
    {SEG.map((s) => (
      <Composition key={s.id} id={s.id} component={s.component} durationInFrames={partFrames(s.id)} fps={FPS} width={W} height={H} />
    ))}
  </>
);
