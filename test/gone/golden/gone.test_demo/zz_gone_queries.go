package demo

import (
	"ecs"
	q0 "gone.test/demo/other"
)

func (w *DemoWorld) DemoQuery() ecs.Seq[DemoQuery] {
	return func(yield func(DemoQuery) bool) {
		for e := range w.DemoEntity.Enum() {
			if !(e.Data == nil || e.When == nil) {
				if !yield(DemoQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Data: e.Data,
					When: e.When,
				}) {
					return
				}
			}
		}
	}
}

func (w *MultiWorld) SharedQuery() ecs.Seq[SharedQuery] {
	return func(yield func(SharedQuery) bool) {
		for e := range w.Alpha.Enum() {
			if !(e.Pos == nil) {
				if !yield(SharedQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Pos: e.Pos,
				}) {
					return
				}
			}
		}
		for e := range w.Beta.Enum() {
			if !(e.Pos == nil) {
				if !yield(SharedQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Pos: e.Pos,
				}) {
					return
				}
			}
		}
	}
}

func (w *OverlayWorld) DemoQuery() ecs.Seq[DemoQuery] {
	return func(yield func(DemoQuery) bool) {
		for e := range w.Overlay.Enum() {
			if !(e.Data == nil) {
				if !yield(DemoQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Data: e.Data,
					When: nil,
				}) {
					return
				}
			}
		}
	}
}

func (w *ScreenWorld) ScreenQuery() ecs.Seq[ScreenQuery] {
	return func(yield func(ScreenQuery) bool) {
		for e := range w.PlainScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  e.View,
					Model: e.Model,
				}) {
					return
				}
			}
		}
		for e := range w.SubScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  &e.View.ScreenView,
					Model: &e.Model.ScreenModel,
				}) {
					return
				}
			}
		}
		for e := range w.DeepScreen.Enum() {
			if !(e.View == nil || e.Model == nil) {
				if !yield(ScreenQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					View:  &e.View.SubScreenView.ScreenView,
					Model: &e.Model.ScreenModel,
				}) {
					return
				}
			}
		}
	}
}

func (w *WidgetsWorld) LabelQuery() ecs.Seq[LabelQuery] {
	return func(yield func(LabelQuery) bool) {
		for e := range w.Button.Enum() {
			if !(e.Label == nil) {
				if !yield(LabelQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Label: &e.Label.BigLabel.Label,
				}) {
					return
				}
			}
		}
		for e := range w.Knob.Enum() {
			if !(e.Label == nil) {
				if !yield(LabelQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Label: &e.Label.BigLabel.Label,
				}) {
					return
				}
			}
		}
	}
}

func (w *WidgetsWorld) ThingQuery() ecs.Seq[q0.ThingQuery] {
	return func(yield func(q0.ThingQuery) bool) {
		for e := range w.Knob.Enum() {
			if !(e.Power == nil) {
				if !yield(q0.ThingQuery{
					Query: ecs.Query{
						Id: e.Id,
					},
					Data: e.Power,
				}) {
					return
				}
			}
		}
	}
}

func querySource_DemoEntity_local_DemoQuery(w ecs.WorldT, yield func(DemoQuery) bool) {
	s, ok := ecs.StorageFor(w, DemoEntity_Type.Id).(*DemoEntityStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Data == nil || e.When == nil) {
			if !yield(DemoQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Data: e.Data,
				When: e.When,
			}) {
				return
			}
		}
	}
}

func querySource_Overlay_local_DemoQuery(w ecs.WorldT, yield func(DemoQuery) bool) {
	s, ok := ecs.StorageFor(w, Overlay_Type.Id).(*OverlayStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Data == nil) {
			if !yield(DemoQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Data: e.Data,
				When: nil,
			}) {
				return
			}
		}
	}
}

func querySource_Button_local_LabelQuery(w ecs.WorldT, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, Button_Type.Id).(*ButtonStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Label == nil) {
			if !yield(LabelQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Label: &e.Label.BigLabel.Label,
			}) {
				return
			}
		}
	}
}

func querySource_Knob_local_LabelQuery(w ecs.WorldT, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Label == nil) {
			if !yield(LabelQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Label: &e.Label.BigLabel.Label,
			}) {
				return
			}
		}
	}
}

func querySource_DeepScreen_local_ScreenQuery(w ecs.WorldT, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, DeepScreen_Type.Id).(*DeepScreenStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.View == nil || e.Model == nil) {
			if !yield(ScreenQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				View:  &e.View.SubScreenView.ScreenView,
				Model: &e.Model.ScreenModel,
			}) {
				return
			}
		}
	}
}

func querySource_PlainScreen_local_ScreenQuery(w ecs.WorldT, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, PlainScreen_Type.Id).(*PlainScreenStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.View == nil || e.Model == nil) {
			if !yield(ScreenQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				View:  e.View,
				Model: e.Model,
			}) {
				return
			}
		}
	}
}

func querySource_SubScreen_local_ScreenQuery(w ecs.WorldT, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, SubScreen_Type.Id).(*SubScreenStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.View == nil || e.Model == nil) {
			if !yield(ScreenQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				View:  &e.View.ScreenView,
				Model: &e.Model.ScreenModel,
			}) {
				return
			}
		}
	}
}

func querySource_Alpha_local_SharedQuery(w ecs.WorldT, yield func(SharedQuery) bool) {
	s, ok := ecs.StorageFor(w, Alpha_Type.Id).(*AlphaStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Pos == nil) {
			if !yield(SharedQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Pos: e.Pos,
			}) {
				return
			}
		}
	}
}

func querySource_Beta_local_SharedQuery(w ecs.WorldT, yield func(SharedQuery) bool) {
	s, ok := ecs.StorageFor(w, Beta_Type.Id).(*BetaStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Pos == nil) {
			if !yield(SharedQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Pos: e.Pos,
			}) {
				return
			}
		}
	}
}

func querySource_Knob_q0_ThingQuery(w ecs.WorldT, yield func(q0.ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !ok {
		return
	}
	for e := range s.Enum() {
		if !(e.Power == nil) {
			if !yield(q0.ThingQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Data: e.Power,
			}) {
				return
			}
		}
	}
}

func RegisterQueries() bool {
	registered := false
	if ecs.RegisterQuery(querySource_DemoEntity_local_DemoQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Overlay_local_DemoQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Button_local_LabelQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Knob_local_LabelQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_DeepScreen_local_ScreenQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_PlainScreen_local_ScreenQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_SubScreen_local_ScreenQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Alpha_local_SharedQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Beta_local_SharedQuery) {
		registered = true
	}
	if ecs.RegisterQuery(querySource_Knob_q0_ThingQuery) {
		registered = true
	}
	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
