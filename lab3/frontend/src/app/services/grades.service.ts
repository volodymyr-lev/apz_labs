import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';

export interface Grade {
  id: number;
  student_id: number;
  student_name: string;
  subject: string;
  grade: number;
  date: string;
  teacher_id: number;
}

export interface GradeStats {
  student_id: string;
  grades: Grade[];
  average: number;
  count: number;
}

@Injectable({
  providedIn: 'root'
})
export class GradesService {
  private restApiUrl = 'http://localhost:8002';
  private eventApiUrl = 'http://localhost:8003';

  constructor(private http: HttpClient) {}

  // REST API
  getGradesRest(params?: any): Observable<Grade[]> {
    return this.http.get<Grade[]>(`${this.restApiUrl}/grades`, { params });
  }

  createGradeRest(grade: Partial<Grade>): Observable<Grade> {
    return this.http.post<Grade>(`${this.restApiUrl}/grades`, grade);
  }

  getStudentStatsRest(studentId: number): Observable<GradeStats> {
    return this.http.get<GradeStats>(`${this.restApiUrl}/stats/student/${studentId}`);
  }

  // Event-Driven API
  getGradesEvent(params?: any): Observable<Grade[]> {
    return this.http.get<Grade[]>(`${this.eventApiUrl}/grades`, { params });
  }

  createGradeEvent(grade: Partial<Grade>): Observable<Grade> {
    return this.http.post<Grade>(`${this.eventApiUrl}/grades`, grade);
  }

  getStudentStatsEvent(studentId: number): Observable<GradeStats> {
    return this.http.get<GradeStats>(`${this.eventApiUrl}/stats/student/${studentId}`);
  }

  updateGrade(id: number, grade: Partial<Grade>, useEvent = false): Observable<Grade> {
    const url = useEvent ? this.eventApiUrl : this.restApiUrl;
    return this.http.put<Grade>(`${url}/grades/${id}`, grade);
  }

  deleteGrade(id: number, useEvent = false): Observable<any> {
    const url = useEvent ? this.eventApiUrl : this.restApiUrl;
    return this.http.delete(`${url}/grades/${id}`);
  }
}
