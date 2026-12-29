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

func querySource_DemoEntity_local_DemoQuery(w ecs.WorldT, part ecs.Part, yield func(DemoQuery) bool) {
	s, ok := ecs.StorageFor(w, DemoEntity_Type.Id).(*DemoEntityStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_DemoEntity_local_DemoQuery(w ecs.WorldT, id ecs.Id) (row DemoQuery, ok bool) {
	s, found := ecs.StorageFor(w, DemoEntity_Type.Id).(*DemoEntityStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q DemoQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Overlay_local_DemoQuery(w ecs.WorldT, part ecs.Part, yield func(DemoQuery) bool) {
	s, ok := ecs.StorageFor(w, Overlay_Type.Id).(*OverlayStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Overlay_local_DemoQuery(w ecs.WorldT, id ecs.Id) (row DemoQuery, ok bool) {
	s, found := ecs.StorageFor(w, Overlay_Type.Id).(*OverlayStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q DemoQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Button_local_LabelQuery(w ecs.WorldT, part ecs.Part, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, Button_Type.Id).(*ButtonStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Button_local_LabelQuery(w ecs.WorldT, id ecs.Id) (row LabelQuery, ok bool) {
	s, found := ecs.StorageFor(w, Button_Type.Id).(*ButtonStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q LabelQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Knob_local_LabelQuery(w ecs.WorldT, part ecs.Part, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Knob_local_LabelQuery(w ecs.WorldT, id ecs.Id) (row LabelQuery, ok bool) {
	s, found := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q LabelQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_DeepScreen_local_ScreenQuery(w ecs.WorldT, part ecs.Part, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, DeepScreen_Type.Id).(*DeepScreenStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_DeepScreen_local_ScreenQuery(w ecs.WorldT, id ecs.Id) (row ScreenQuery, ok bool) {
	s, found := ecs.StorageFor(w, DeepScreen_Type.Id).(*DeepScreenStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q ScreenQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_PlainScreen_local_ScreenQuery(w ecs.WorldT, part ecs.Part, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, PlainScreen_Type.Id).(*PlainScreenStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_PlainScreen_local_ScreenQuery(w ecs.WorldT, id ecs.Id) (row ScreenQuery, ok bool) {
	s, found := ecs.StorageFor(w, PlainScreen_Type.Id).(*PlainScreenStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q ScreenQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_SubScreen_local_ScreenQuery(w ecs.WorldT, part ecs.Part, yield func(ScreenQuery) bool) {
	s, ok := ecs.StorageFor(w, SubScreen_Type.Id).(*SubScreenStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_SubScreen_local_ScreenQuery(w ecs.WorldT, id ecs.Id) (row ScreenQuery, ok bool) {
	s, found := ecs.StorageFor(w, SubScreen_Type.Id).(*SubScreenStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q ScreenQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Alpha_local_SharedQuery(w ecs.WorldT, part ecs.Part, yield func(SharedQuery) bool) {
	s, ok := ecs.StorageFor(w, Alpha_Type.Id).(*AlphaStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Alpha_local_SharedQuery(w ecs.WorldT, id ecs.Id) (row SharedQuery, ok bool) {
	s, found := ecs.StorageFor(w, Alpha_Type.Id).(*AlphaStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q SharedQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Beta_local_SharedQuery(w ecs.WorldT, part ecs.Part, yield func(SharedQuery) bool) {
	s, ok := ecs.StorageFor(w, Beta_Type.Id).(*BetaStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Beta_local_SharedQuery(w ecs.WorldT, id ecs.Id) (row SharedQuery, ok bool) {
	s, found := ecs.StorageFor(w, Beta_Type.Id).(*BetaStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q SharedQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_Knob_q0_ThingQuery(w ecs.WorldT, part ecs.Part, yield func(q0.ThingQuery) bool) {
	s, ok := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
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

func queryRow_Knob_q0_ThingQuery(w ecs.WorldT, id ecs.Id) (row q0.ThingQuery, ok bool) {
	s, found := ecs.StorageFor(w, Knob_Type.Id).(*KnobStorage)
	if !found {
		return
	}
	e, found := s.load(id)
	if !found {
		return
	}
	yield := func(q q0.ThingQuery) bool {
		row, ok = q, true
		return false
	}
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
	return
}

func querySource_q0_Gadget_local_LabelQuery(w ecs.WorldT, part ecs.Part, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, q0.Gadget_Type.Id).(*q0.GadgetStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
		if !(e.Label == nil) {
			if !yield(LabelQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Label: &e.Label.Label,
			}) {
				return
			}
		}
	}
}

func queryRow_q0_Gadget_local_LabelQuery(w ecs.WorldT, id ecs.Id) (row LabelQuery, ok bool) {
	e, found := q0.Gadget{}.EcsLoad(id)
	if !found {
		return
	}
	yield := func(q LabelQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Label == nil) {
		if !yield(LabelQuery{
			Query: ecs.Query{
				Id: e.Id,
			},
			Label: &e.Label.Label,
		}) {
			return
		}
	}
	return
}

func querySource_q0_Widget_local_LabelQuery(w ecs.WorldT, part ecs.Part, yield func(LabelQuery) bool) {
	s, ok := ecs.StorageFor(w, q0.Widget_Type.Id).(*q0.WidgetStorage)
	if !ok {
		return
	}
	for e := range s.EnumPart(part) {
		if !(e.Label == nil) {
			if !yield(LabelQuery{
				Query: ecs.Query{
					Id: e.Id,
				},
				Label: e.Label,
			}) {
				return
			}
		}
	}
}

func queryRow_q0_Widget_local_LabelQuery(w ecs.WorldT, id ecs.Id) (row LabelQuery, ok bool) {
	e, found := q0.Widget{}.EcsLoad(id)
	if !found {
		return
	}
	yield := func(q LabelQuery) bool {
		row, ok = q, true
		return false
	}
	if !(e.Label == nil) {
		if !yield(LabelQuery{
			Query: ecs.Query{
				Id: e.Id,
			},
			Label: e.Label,
		}) {
			return
		}
	}
	return
}

func RegisterQueries() bool {
	registered := false
	ecs.RegisterQueryEntity(Alpha_Type.Id)
	ecs.RegisterQueryEntity(Beta_Type.Id)
	ecs.RegisterQueryEntity(Button_Type.Id)
	ecs.RegisterQueryEntity(DeepScreen_Type.Id)
	ecs.RegisterQueryEntity(DemoEntity_Type.Id)
	ecs.RegisterQueryEntity(ImportedData_Type.Id)
	ecs.RegisterQueryEntity(Knob_Type.Id)
	ecs.RegisterQueryEntity(Linker_Type.Id)
	ecs.RegisterQueryEntity(Overlay_Type.Id)
	ecs.RegisterQueryEntity(PairEntity_Type.Id)
	ecs.RegisterQueryEntity(PlainScreen_Type.Id)
	ecs.RegisterQueryEntity(ShadowEntity_Type.Id)
	ecs.RegisterQueryEntity(Squaddie_Type.Id)
	ecs.RegisterQueryEntity(SubScreen_Type.Id)
	ecs.RegisterQueryEntity(TempEntity_Type.Id)
	ecs.RegisterQueryEntity(Watcher_Type.Id)
	if ecs.RegisterQueryPart(DemoEntity_Type.Id, querySource_DemoEntity_local_DemoQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(DemoEntity_Type.Id, queryRow_DemoEntity_local_DemoQuery)
	if ecs.RegisterQueryPart(Overlay_Type.Id, querySource_Overlay_local_DemoQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Overlay_Type.Id, queryRow_Overlay_local_DemoQuery)
	if ecs.RegisterQueryPart(Button_Type.Id, querySource_Button_local_LabelQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Button_Type.Id, queryRow_Button_local_LabelQuery)
	if ecs.RegisterQueryPart(Knob_Type.Id, querySource_Knob_local_LabelQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Knob_Type.Id, queryRow_Knob_local_LabelQuery)
	if ecs.RegisterQueryPart(DeepScreen_Type.Id, querySource_DeepScreen_local_ScreenQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(DeepScreen_Type.Id, queryRow_DeepScreen_local_ScreenQuery)
	if ecs.RegisterQueryPart(PlainScreen_Type.Id, querySource_PlainScreen_local_ScreenQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(PlainScreen_Type.Id, queryRow_PlainScreen_local_ScreenQuery)
	if ecs.RegisterQueryPart(SubScreen_Type.Id, querySource_SubScreen_local_ScreenQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(SubScreen_Type.Id, queryRow_SubScreen_local_ScreenQuery)
	if ecs.RegisterQueryPart(Alpha_Type.Id, querySource_Alpha_local_SharedQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Alpha_Type.Id, queryRow_Alpha_local_SharedQuery)
	if ecs.RegisterQueryPart(Beta_Type.Id, querySource_Beta_local_SharedQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Beta_Type.Id, queryRow_Beta_local_SharedQuery)
	if ecs.RegisterQueryPart(Knob_Type.Id, querySource_Knob_q0_ThingQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(Knob_Type.Id, queryRow_Knob_q0_ThingQuery)
	if ecs.RegisterQueryPart(q0.Gadget_Type.Id, querySource_q0_Gadget_local_LabelQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(q0.Gadget_Type.Id, queryRow_q0_Gadget_local_LabelQuery)
	if ecs.RegisterQueryPart(q0.Widget_Type.Id, querySource_q0_Widget_local_LabelQuery) {
		registered = true
	}
	ecs.RegisterQueryRow(q0.Widget_Type.Id, queryRow_q0_Widget_local_LabelQuery)
	return registered
}

func init() {
	ecs.RegisterQueryPackage(RegisterQueries)
}
